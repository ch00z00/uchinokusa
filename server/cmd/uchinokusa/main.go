// uchinokusa は、API サーバー・マイグレーション・初期データの投入を、サブコマンドで実行する。
//
//	uchinokusa serve    API サーバーを起動する
//	uchinokusa migrate  データベースのマイグレーションを実行する
//	uchinokusa seed     植物マスタの初期データを投入する
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	// タイムゾーンのデータをバイナリに埋め込む。実行環境（コンテナ）に tzdata がなくても、
	// 端末のタイムゾーンの検証とリマインダーの判定ができるようにする
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ch00z00/uchinokusa/server/db"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/apple"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/fakeweather"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/firebase"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/gcp"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/openmeteo"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/seedfile"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/ws"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/config"
	"github.com/ch00z00/uchinokusa/server/internal/job"
	"github.com/ch00z00/uchinokusa/server/internal/logging"
)

const usage = `usage: uchinokusa <command>

commands:
  serve    start the API server
  migrate  run database migrations
  seed     load the plant species master data`

var errUsage = errors.New(usage)

// shutdownTimeout は、停止の合図を受けてから、処理中のリクエストの完了を待つ時間である。
// Cloud Run は SIGTERM のあと10秒で強制終了するため、それより短くする。
const shutdownTimeout = 8 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type command func(ctx context.Context, cfg config.Config, logger *slog.Logger) error

var commands = map[string]command{
	"serve":   serve,
	"migrate": migrate,
	"seed":    seed,
}

// run は、サブコマンドを振り分けて実行する。テストしやすいように、外部への依存を引数で受け取る。
func run(ctx context.Context, args []string, getenv func(string) string, logOut io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return errUsage
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	logger := slog.New(logging.NewHandler(logOut, cfg.LogLevel))

	return cmd(ctx, cfg, logger)
}

// seed は、植物マスタの初期データ（db/seeds/species.yaml）を検証してから投入する。
// slug をキーに追加・上書きするので、何度実行しても同じ結果になる。データに誤りがあれば、何も投入しない。
func seed(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	list, err := seedfile.ParseSpecies(bytes.NewReader(db.SpeciesSeed))
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	res, err := postgres.NewSpeciesRepository(pool).UpsertAll(ctx, list)
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	logger.Info("species seeded", slog.Int("inserted", res.Inserted), slog.Int("updated", res.Updated))
	return nil
}

// migrate は、まだ適用していないマイグレーションをすべて適用する。
func migrate(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if err := postgres.Migrate(ctx, cfg.DatabaseURL); err != nil {
		return err
	}
	logger.Info("migrations applied")
	return nil
}

// newJobs は、定期ジョブの実行の仕組みを作る。ジョブの設定（JOB_AUDIENCE・JOB_SERVICE_ACCOUNT）がなければ、
// エンドポイントを登録しないよう nil を返す（ローカルの開発）。
func newJobs(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, advisors *advisor.Registry, advice job.HouseholdEvaluator, places *app.HouseholdPlaceResolver, forecasts *app.WeatherUpdater) (httpapi.JobRunner, httpapi.JobTokenVerifier, error) {
	if cfg.JobAudience == "" {
		logger.Warn("job endpoints are disabled (JOB_AUDIENCE is not set)")
		return nil, nil, nil
	}
	verifier, err := gcp.NewJobVerifier(ctx, cfg.JobAudience, cfg.JobServiceAccount)
	if err != nil {
		return nil, nil, err
	}
	messenger, err := firebase.NewMessenger(ctx, cfg.FirebaseProjectID, cfg.FirebaseCredentialsFile, logger)
	if err != nil {
		return nil, nil, err
	}
	push := app.NewPushService(postgres.NewDeviceRepository(pool), messenger, logger)
	// ジョブは、ここに登録する。Cloud Scheduler からの呼び出しは POST /internal/jobs/<Name()>（docs/decisions/0031）
	runner, err := job.NewRunner(postgres.NewJobLocker(pool, logger), logger, time.Now,
		job.NewNotifications(postgres.NewOutboxRepository(pool), push, time.Now, logger), // 1分ごと（docs/decisions/0032）
		job.NewReminders(postgres.NewReminderRepository(pool), push, time.Now, logger),   // 5分ごと（docs/decisions/0033）
		job.NewSeasons(postgres.NewSeasonRepository(pool), time.Now),                     // 1時間ごと（docs/decisions/0034）
		job.NewDailyAdvice(advisors, postgres.NewPlantRepository(pool), advice),          // 1日1回（docs/decisions/0034）
		// 1日4回。朝の回は daily-advice より前（weather-advice の設計の WeatherFetchJob）
		job.NewWeatherFetch(places, postgres.NewWeatherRepository(pool), forecasts, logger),
	)
	if err != nil {
		return nil, nil, err
	}
	return runner, verifier, nil
}

// newAppleRevoker は、Sign in with Apple のトークンを失効させる仕組みを作る。設定（APPLE_*）がなければ nil を返す
// （Apple でサインインしたユーザーのアカウントは削除できない。ローカルの開発）。
// 型のある nil をインターフェースに入れると nil と比べられなくなるので、インターフェースの型で返す。
func newAppleRevoker(cfg config.Config, logger *slog.Logger) (app.AppleRevoker, error) {
	if cfg.Apple == nil {
		logger.Warn("apple token revocation is disabled (APPLE_* is not set); apple users cannot delete their accounts")
		return nil, nil
	}
	key, err := apple.ParsePrivateKey([]byte(cfg.Apple.PrivateKey))
	if err != nil {
		return nil, err
	}
	return apple.NewRevoker(apple.Config{TeamID: cfg.Apple.TeamID, KeyID: cfg.Apple.KeyID, ClientID: cfg.Apple.ClientID, PrivateKey: key},
		&http.Client{Timeout: 10 * time.Second}, time.Now), nil
}

// newAdvisors は、助言プロバイダの一覧を作る。新しいプロバイダは、ここに登録する（docs/decisions/0027）。
func newAdvisors() (*advisor.Registry, error) {
	return advisor.NewRegistry(
		advisor.Repotting{},
		// 天気の助言。日次のジョブと、予報の更新・地点が決まったときに呼ばれる。規則は起動時に Validate 済み（weather-advice）
		advisor.Weather{Rules: advisor.DefaultWeatherRules},
		// 冬の取り込みの警告。天気によらず、日次のジョブで呼ばれる（weather-advice 要件10）
		advisor.Winter{},
	)
}

// newWeatherProvider は、設定（WEATHER_PROVIDER）で選んだ天気の提供元を作る（weather-advice）。
func newWeatherProvider(cfg config.Config, logger *slog.Logger) app.WeatherProvider {
	if cfg.WeatherProvider == config.WeatherFake {
		logger.Warn("weather provider is fake (WEATHER_PROVIDER=fake); fixed places and forecasts are used")
		return fakeweather.New(time.Now)
	}
	// 1回の問い合わせを10秒で打ち切る（呼び出し元が、より短いタイムアウトを ctx で渡すこともある）
	return openmeteo.New(&http.Client{Timeout: 10 * time.Second}, time.Now)
}

// serve は、HTTP サーバーを起動し、ctx が終わったらグレースフルに停止する。
func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	if cfg.InviteBaseURL == nil {
		return errors.New("INVITE_BASE_URL is required to serve")
	}
	// 天気の助言の園芸の値に、出典のない値や単位の誤りがあれば起動しない（要件8-2、docs/decisions/0041）
	if err := advisor.DefaultWeatherRules.Validate(); err != nil {
		return fmt.Errorf("weather rules: %w", err)
	}

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	verifier, err := firebase.NewVerifier(ctx, cfg.FirebaseProjectID, cfg.FirebaseCredentialsFile)
	if err != nil {
		return err
	}

	appleRevoker, err := newAppleRevoker(cfg, logger)
	if err != nil {
		return err
	}
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	taskRepo := postgres.NewCareTaskRepository(pool)
	plantRepo := postgres.NewPlantRepository(pool)
	householdRepo := postgres.NewHouseholdRepository(pool)
	advisors, err := newAdvisors()
	if err != nil {
		return err
	}
	suggestions := app.NewSuggestionService(postgres.NewSuggestionRepository(pool), advisors, authz, time.Now, logger)
	weather := newWeatherProvider(cfg, logger)
	// 地点の予報の取得（ジョブと、世帯の位置が決まった直後）と、世帯の地域からの位置の引き当て。
	// 予報が変わった・地点が決まったら天気の助言を評価し、地点がなくなったら撤回する（weather-advice 要件1-5・7-8）
	forecasts := app.NewWeatherUpdater(postgres.NewWeatherRepository(pool), weather, suggestions, time.Now, logger)
	places := app.NewHouseholdPlaceResolver(householdRepo, weather, forecasts, suggestions, logger)
	hub := ws.NewHub(authz, logger)
	jobs, jobAuth, err := newJobs(ctx, cfg, pool, logger, advisors, suggestions, places, forecasts)
	if err != nil {
		return err
	}
	router := httpapi.NewRouter(httpapi.Deps{
		Logger:         logger,
		Verifier:       verifier,
		Accounts:       app.NewAccountService(postgres.NewUserRepository(pool), postgres.NewDeviceRepository(pool), verifier, appleRevoker),
		Households:     app.NewHouseholdService(householdRepo, authz, places),
		Members:        app.NewMembershipService(postgres.NewMemberRepository(pool), authz),
		Invitations:    app.NewInvitationService(postgres.NewInvitationRepository(pool), authz, cfg.InviteBaseURL),
		Species:        app.NewSpeciesService(postgres.NewSpeciesRepository(pool)),
		Locations:      app.NewLocationService(postgres.NewLocationRepository(pool), authz, suggestions),
		Plants:         app.NewPlantService(plantRepo, authz, suggestions),
		Tasks:          app.NewCareTaskService(taskRepo, authz, time.Now, suggestions),
		Records:        app.NewCareRecordService(postgres.NewCareRecordRepository(pool), taskRepo, authz, time.Now),
		Today:          app.NewTodayService(postgres.NewTodayRepository(pool), authz, time.Now),
		Notes:          app.NewNoteService(postgres.NewNoteRepository(pool), plantRepo, authz),
		Calendar:       app.NewCalendarService(postgres.NewCalendarRepository(pool), authz, time.Now),
		Suggestions:    suggestions,
		Realtime:       hub,
		Jobs:           jobs,
		JobAuth:        jobAuth,
		AllowedOrigins: cfg.AllowedOrigins,
	})
	srv := &http.Server{
		Addr:              net.JoinHostPort("", strconv.Itoa(cfg.Port)),
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second, // ヘッダーを少しずつ送る攻撃（Slowloris）への対策
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	// 変更イベントを受け取り（どのインスタンスで起きた変更も届く）、WebSocket の接続に配る。
	// LISTEN をつなぎ直したときは、切れていた間のイベントを取りこぼしているので、すべての接続をつなぎ直させる（docs/decisions/0030）
	listenerCtx, stopListener := context.WithCancel(ctx)
	defer stopListener()
	listener := postgres.NewChangeListener(pool, logger)
	listener.OnListen = hub.Reset
	go func() {
		_ = listener.Run(listenerCtx, hub.Publish)
	}()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server started", slog.Int("port", cfg.Port))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		// ポートが使用中など、起動に失敗した場合
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	// WebSocket の接続は srv.Shutdown が待たないので、先に閉じて、アプリにほかのインスタンスへつなぎ直させる
	hub.Shutdown()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	logger.Info("server stopped")
	return nil
}

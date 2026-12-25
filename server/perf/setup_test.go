//go:build perf

// Package perf_test は、設計の性能の目標を確かめる（タスク 20.3。docs/decisions/0038）。
//
// 時間を測るテストは、PC の混み具合で結果が揺れるので、普段のテストとは分け、ビルドタグ perf を付けた。
// `make test-perf`（`go test -tags perf -v ./perf/`）で流す。Docker が要る。
//
// 本番の serve と同じ組み立て（本物の PostgreSQL・リポジトリ・サービス・ルーター・認証のミドルウェア・WebSocket の Hub・
// LISTEN の受け取り）で測り、偽物にするのは ID トークンの検証だけにする。
package perf_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/ws"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// tokenVerifier は、ID トークンの検証の偽物である。トークンをそのまま Firebase の UID とみなす。
type tokenVerifier struct{}

func (tokenVerifier) Verify(_ context.Context, token string) (domain.Identity, error) {
	return domain.Identity{UID: token, Name: "perf", Provider: "google.com"}, nil
}

// noIdentities は、アカウントの削除で Firebase のユーザーを消す処理の偽物である（性能のテストでは呼ばない）。
type noIdentities struct{}

func (noIdentities) DeleteUser(context.Context, string) error { return nil }

// server は、本番の serve と同じ組み立ての API サーバーである。
type server struct {
	pool *pgxpool.Pool
	hub  *ws.Hub
	url  string // http://127.0.0.1:port
}

// newServer は、cmd/uchinokusa/main.go の serve と同じ部品で API サーバーを立てる（定期ジョブを除く）。
// configure で、Hub の設定（ping の間隔など）を変えられる。
func newServer(t *testing.T, configure ...func(*ws.Hub)) *server {
	t.Helper()
	pool := pgtest.New(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	taskRepo := postgres.NewCareTaskRepository(pool)
	plantRepo := postgres.NewPlantRepository(pool)
	advisors, err := advisor.NewRegistry(advisor.Repotting{}, advisor.Weather{Rules: advisor.DefaultWeatherRules})
	if err != nil {
		t.Fatal(err)
	}
	hub := ws.NewHub(authz, logger)
	for _, c := range configure {
		c(hub)
	}
	suggestions := app.NewSuggestionService(postgres.NewSuggestionRepository(pool), advisors, authz, time.Now, logger)
	router := httpapi.NewRouter(httpapi.Deps{
		Logger:      logger,
		Verifier:    tokenVerifier{},
		Accounts:    app.NewAccountService(postgres.NewUserRepository(pool), postgres.NewDeviceRepository(pool), noIdentities{}, nil),
		Households:  app.NewHouseholdService(postgres.NewHouseholdRepository(pool), authz, nil),
		Members:     app.NewMembershipService(postgres.NewMemberRepository(pool), authz),
		Species:     app.NewSpeciesService(postgres.NewSpeciesRepository(pool)),
		Locations:   app.NewLocationService(postgres.NewLocationRepository(pool), authz, suggestions),
		Plants:      app.NewPlantService(plantRepo, authz, suggestions),
		Tasks:       app.NewCareTaskService(taskRepo, authz, time.Now, suggestions),
		Records:     app.NewCareRecordService(postgres.NewCareRecordRepository(pool), taskRepo, authz, time.Now),
		Today:       app.NewTodayService(postgres.NewTodayRepository(pool), authz, time.Now),
		Notes:       app.NewNoteService(postgres.NewNoteRepository(pool), plantRepo, authz),
		Calendar:    app.NewCalendarService(postgres.NewCalendarRepository(pool), authz, time.Now),
		Suggestions: suggestions,
		Realtime:    hub,
	})

	// 変更イベントの受け取り（LISTEN）を、Hub の配信につなぐ。受け取れる状態になるまで待つ
	ctx, cancel := context.WithCancel(context.Background())
	listening := make(chan struct{}, 1)
	listener := postgres.NewChangeListener(pool, logger)
	listener.OnListen = func() {
		hub.Reset()
		select {
		case listening <- struct{}{}:
		default:
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = listener.Run(ctx, hub.Publish)
	}()
	select {
	case <-listening:
	case <-time.After(10 * time.Second):
		t.Fatal("change listener did not start")
	}

	srv := httptest.NewServer(router)
	t.Cleanup(func() {
		hub.Shutdown()
		srv.Close()
		cancel()
		<-done
	})
	return &server{pool: pool, hub: hub, url: srv.URL}
}

// exec は、データを作る SQL を流す。
func (s *server) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("exec: %v\n%s", err, sql)
	}
}

// get は、uid のユーザーとして GET し、ステータスを確かめる。
func (s *server) get(t *testing.T, client *http.Client, uid, path string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+uid)
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body) // 本文を読み切るまでを、応答の時間に含める
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status = %d", path, res.StatusCode)
	}
}

// percentile は、昇順に並べた時間の p 分位（0〜100）を返す（最も近い順位の方法）。
func percentile(sorted []time.Duration, p int) time.Duration {
	i := (len(sorted)*p + 99) / 100 // ceil(n * p / 100)
	return sorted[max(i, 1)-1]
}

// stats は、時間の p50・p95・最大を返す。
func stats(d []time.Duration) (p50, p95, maxD time.Duration) {
	s := slices.Clone(d)
	slices.Sort(s)
	return percentile(s, 50), percentile(s, 95), s[len(s)-1]
}

// getJSON は、uid のユーザーとして GET し、本文を v に読み込む。
func (s *server) getJSON(t *testing.T, uid, path string, v any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+uid)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status = %d", path, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

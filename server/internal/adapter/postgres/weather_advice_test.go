package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/fakeweather"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/job"
)

// 天気の助言を、本番と同じプロバイダと規則で、実際の DB とジョブに通して確かめる（weather-advice タスク 4.1・4.5・8.2）。

// heatProvider は、最高気温を決められる提供元である。位置の引き当ては fakeweather に任せる。
type heatProvider struct {
	*fakeweather.Provider
	mu   sync.Mutex
	maxC float64
}

func (p *heatProvider) setMax(c float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.maxC = c
}

func (p *heatProvider) Forecasts(ctx context.Context, points []domain.GridPoint, days int) ([]domain.Forecast, []domain.GridPoint, error) {
	got, failed, err := p.Provider.Forecasts(ctx, points, days)
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range got {
		for j := range got[i].Days {
			v := p.maxC
			got[i].Days[j].TempMaxC = &v
		}
	}
	return got, failed, err
}

func TestWeatherAdvice_WithDatabase(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	households := postgres.NewHouseholdRepository(pool)
	weatherRepo := postgres.NewWeatherRepository(pool)
	suggestionRepo := postgres.NewSuggestionRepository(pool)
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	// 本番（cmd/uchinokusa の newAdvisors）と同じプロバイダと規則
	registry, err := advisor.NewRegistry(advisor.Repotting{}, advisor.Weather{Rules: advisor.DefaultWeatherRules})
	if err != nil {
		t.Fatal(err)
	}
	suggestions := app.NewSuggestionService(suggestionRepo, registry, authz, time.Now, discardLogger)
	provider := &heatProvider{Provider: fakeweather.New(time.Now), maxC: 36} // 暑さのしきい値は35℃
	updater := app.NewWeatherUpdater(weatherRepo, provider, suggestions, time.Now, discardLogger)
	places := app.NewHouseholdPlaceResolver(households, provider, updater, suggestions, discardLogger)
	svc := app.NewHouseholdService(households, authz, places)
	fetch := job.NewWeatherFetch(places, weatherRepo, updater, discardLogger)
	daily := job.NewDailyAdvice(registry, postgres.NewPlantRepository(pool), suggestions)
	todayList := app.NewTodayService(postgres.NewTodayRepository(pool), authz, time.Now)
	alice, bob := createUser(t, pool, "uid-alice"), createUser(t, pool, "uid-bob")

	// 地域がそろわない世帯に、屋外の植物2つと室内の植物を置き、あとから市区町村を入れる
	h, err := svc.Create(ctx, alice, "自宅", ptrTo("東京都"), nil)
	if err != nil {
		t.Fatal(err)
	}
	addMember(t, pool, h.ID, bob, domain.RoleViewer) // 閲覧者も、まとめた助言を自分の画面から見送れる（要件11-4）
	newPlant := func(name string, indoor bool) uuid.UUID {
		t.Helper()
		var loc, plant uuid.UUID
		if err := pool.QueryRow(ctx, `INSERT INTO locations (household_id, name, is_indoor) VALUES ($1, $2, $3) RETURNING id`,
			h.ID, name+"の置き場所", indoor).Scan(&loc); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO plants (household_id, name, location_id) VALUES ($1, $2, $3) RETURNING id`,
			h.ID, name, loc).Scan(&plant); err != nil {
			t.Fatal(err)
		}
		return plant
	}
	newPlant("ローズマリー", false)
	newPlant("レモン", false)
	newPlant("モンステラ", true) // 室内の植物には、暑さの助言を作らない
	today := domain.TodayIn(time.Now(), "Asia/Tokyo")
	heatKey := advisor.GroupDedupeKey("weather:heat_outdoor", today)
	// heatRow は、今日の暑さのまとめた助言の行（ID と状態）である。なければ uuid.Nil
	heatRow := func() (uuid.UUID, string) {
		t.Helper()
		var id uuid.UUID
		var st string
		err := pool.QueryRow(ctx, `SELECT id, status FROM suggestions WHERE household_id = $1 AND dedupe_key = $2`, h.ID, heatKey).Scan(&id, &st)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return id, st
	}
	// heatFor は、メンバーの今日やること一覧の、暑さのまとめた助言の植物名である。助言がなければ nil
	heatFor := func(user uuid.UUID) []string {
		t.Helper()
		list, err := todayList.List(ctx, user, h.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list.HouseholdAdvice {
			if a.Suggestion.GroupKey == "weather:heat_outdoor" {
				names := []string{}
				for _, p := range a.Plants {
					names = append(names, p.Name)
				}
				return names
			}
		}
		return nil
	}
	runJob := func(j interface {
		Run(context.Context) (job.Result, error)
	}) {
		t.Helper()
		if _, err := j.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	setMaxAndFetch := func(c float64) {
		t.Helper()
		provider.setMax(c)
		runJob(fetch)
	}

	// 1. 市区町村を入れると、地点が決まり、予報を取って、その場で屋外の植物2つに、暑さの助言を世帯に1件にまとめて作る（要件7-8・11-1）
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	heat, st := heatRow()
	if heat == uuid.Nil || st != "pending" {
		t.Fatalf("after the point was resolved: heat advice = %s (%s), want one pending advice", heat, st)
	}
	list, err := todayList.List(ctx, alice, h.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if list.Weather == nil || list.Weather.Label != "東京都 世田谷区" || *list.Weather.Day.TempMaxC != 36 || list.Weather.Stale ||
		len(list.PlantAdvice) != 0 || len(list.HouseholdAdvice) != 1 {
		t.Fatalf("today list: weather = %+v, plantAdvice = %+v, householdAdvice = %+v", list.Weather, list.PlantAdvice, list.HouseholdAdvice)
	}
	s := list.HouseholdAdvice[0].Suggestion
	if s.ID != heat || s.ProviderID != advisor.WeatherAdvisorID || s.PlantID != uuid.Nil || s.MessageKey != "weather.heat_outdoor" ||
		s.ValidFrom != today || s.ValidUntil != today {
		t.Fatalf("today list: heat advice = %+v", s)
	}
	var reason map[string]float64
	if err := json.Unmarshal(s.ReasonParams, &reason); err != nil || reason["tempMax"] != 36 || reason["threshold"] != 35 {
		t.Fatalf("heat advice reason params = %s (%v)", s.ReasonParams, err)
	}
	if got := heatFor(alice); !slices.Equal(got, []string{"レモン", "ローズマリー"}) {
		t.Fatalf("heat advice plants = %v", got)
	}
	// まとめた助言は、提案の一覧（植物の画面）には出さない
	if got, err := suggestionRepo.ListActive(ctx, h.ID, today); err != nil || len(got) != 0 {
		t.Fatalf("active suggestions = %+v (%v), want none", got, err)
	}

	// 2. 天気の取得のジョブで予報が変わり、出さなくなったら、今日の助言を撤回する。変更はほかのメンバーに知らせる
	w := watchChanges(t, pool)
	assertChanges(t, w, func() []change {
		setMaxAndFetch(20)
		return []change{
			{h.ID, domain.ChangeWeather, h.ID, domain.ChangeUpdated, uuid.Nil},
			{h.ID, domain.ChangeSuggestion, heat, domain.ChangeUpdated, uuid.Nil},
		}
	})
	if _, st := heatRow(); st != "expired" || heatFor(alice) != nil {
		t.Fatalf("after the forecast cooled down: status = %s, plants = %v", st, heatFor(alice))
	}

	// 3. また暑くなれば、同じ1件を未回答に戻す
	setMaxAndFetch(36)
	if id, st := heatRow(); id != heat || st != "pending" {
		t.Fatalf("after the forecast heated up again: %s (%s)", id, st)
	}

	// 4. 日次のジョブで、同じ予報なら増えも消えもしない。日が変わって期限が切れた助言は、日次のジョブが作り直す
	// （ここでは、期限切れを直接 expired にしてまねる）
	runJob(daily)
	if id, st := heatRow(); id != heat || st != "pending" || len(heatFor(alice)) != 2 {
		t.Fatalf("after the daily job: %s (%s), plants = %v", id, st, heatFor(alice))
	}
	if _, err := pool.Exec(ctx, `UPDATE suggestions SET status = 'expired' WHERE id = $1`, heat); err != nil {
		t.Fatal(err)
	}
	runJob(daily)
	if _, st := heatRow(); st != "pending" {
		t.Fatalf("after the daily job on an expired advice: status = %s", st)
	}

	// 5. 市区町村を消すと、地点がなくなり、天気の助言を撤回する（要件1-5）。入れ直せば戻る
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("")); err != nil {
		t.Fatal(err)
	}
	if _, st := heatRow(); st != "expired" {
		t.Fatalf("after the city was cleared: status = %s", st)
	}
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	if _, st := heatRow(); st != "pending" {
		t.Fatalf("after the city was set again: status = %s", st)
	}

	// 6. アリスが見送ると、アリスの画面からだけ消え、ボブには出続ける（要件11-2）。予報が変わって戻っても、
	// 日次のジョブでも、その日のうちはアリスに示さない（要件7-6）
	if _, err := suggestions.Dismiss(ctx, alice, heat, domain.DismissInput{}); err != nil {
		t.Fatal(err)
	}
	setMaxAndFetch(20)
	setMaxAndFetch(37)
	runJob(daily)
	if _, st := heatRow(); st != "pending" || heatFor(alice) != nil || len(heatFor(bob)) != 2 {
		t.Fatalf("after alice dismissed: status = %s, alice = %v, bob = %v", st, heatFor(alice), heatFor(bob))
	}
	// 同じ日に屋外の植物が増えたら、アリスにも、増えた植物だけを示す（要件11-3）
	newPlant("ゆず", false)
	runJob(daily)
	if got := heatFor(alice); !slices.Equal(got, []string{"ゆず"}) {
		t.Fatalf("after a plant was added: alice = %v, want only the new plant", got)
	}
	if got := heatFor(bob); len(got) != 3 {
		t.Fatalf("after a plant was added: bob = %v", got)
	}
	// 閲覧者のボブも見送れ、アリスの表示は変わらない
	if _, err := suggestions.Dismiss(ctx, bob, heat, domain.DismissInput{}); err != nil {
		t.Fatal(err)
	}
	if heatFor(bob) != nil || !slices.Equal(heatFor(alice), []string{"ゆず"}) {
		t.Fatalf("after bob dismissed: bob = %v, alice = %v", heatFor(bob), heatFor(alice))
	}

	// 7. 天気の助言のために、プッシュ通知を送らない（要件7-9）
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notification_outbox`).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != 0 {
		t.Errorf("notification_outbox = %d rows, want none for the weather advice", queued)
	}
}

// 偽物の天気の提供元（WEATHER_PROVIDER=fake）で、市区町村を「あつい市」にすると、屋外の植物に暑さの助言が出る。
// 別の市区町村に変えると、助言は撤回される（weather-advice タスク 7.1 の E2E の前提）。
func TestWeatherAdvice_FakeHotCity(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	households := postgres.NewHouseholdRepository(pool)
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	registry, err := advisor.NewRegistry(advisor.Repotting{}, advisor.Weather{Rules: advisor.DefaultWeatherRules})
	if err != nil {
		t.Fatal(err)
	}
	suggestions := app.NewSuggestionService(postgres.NewSuggestionRepository(pool), registry, authz, time.Now, discardLogger)
	provider := fakeweather.New(time.Now)
	updater := app.NewWeatherUpdater(postgres.NewWeatherRepository(pool), provider, suggestions, time.Now, discardLogger)
	svc := app.NewHouseholdService(households, authz, app.NewHouseholdPlaceResolver(households, provider, updater, suggestions, discardLogger))
	today := app.NewTodayService(postgres.NewTodayRepository(pool), authz, time.Now)
	alice := createUser(t, pool, "uid-alice")

	h, err := svc.Create(ctx, alice, "自宅", ptrTo("東京都"), ptrTo("世田谷区"))
	if err != nil {
		t.Fatal(err)
	}
	var loc uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO locations (household_id, name, is_indoor) VALUES ($1, 'ベランダ', false) RETURNING id`, h.ID).Scan(&loc); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO plants (household_id, name, location_id) VALUES ($1, 'ローズマリー', $2)`, h.ID, loc); err != nil {
		t.Fatal(err)
	}
	list := func() domain.TodayList {
		t.Helper()
		got, err := today.List(ctx, alice, h.ID, nil)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// ふつうの市区町村は穏やかな晴れで、天気は出るが、助言は出ない
	suggestions.EvaluateHousehold(ctx, h.ID, advisor.TriggerDaily)
	if got := list(); got.Weather == nil || len(got.HouseholdAdvice) != 0 {
		t.Fatalf("mild city: weather = %+v, householdAdvice = %+v", got.Weather, got.HouseholdAdvice)
	}
	// あつい市にすると、暑い日の予報になり、屋外の植物に暑さの助言が出る
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("沖縄県"), ptrTo(fakeweather.HotCity)); err != nil {
		t.Fatal(err)
	}
	got := list()
	if got.Weather == nil || got.Weather.Label != "沖縄県 "+fakeweather.HotCity || *got.Weather.Day.TempMaxC != fakeweather.HotMaxC ||
		len(got.HouseholdAdvice) != 1 || got.HouseholdAdvice[0].Suggestion.MessageKey != "weather.heat_outdoor" ||
		len(got.HouseholdAdvice[0].Plants) != 1 || got.HouseholdAdvice[0].Plants[0].Name != "ローズマリー" {
		t.Fatalf("hot city: weather = %+v, householdAdvice = %+v", got.Weather, got.HouseholdAdvice)
	}
	// ふつうの市区町村に戻すと、助言は撤回される
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	if got := list(); got.Weather == nil || len(got.HouseholdAdvice) != 0 {
		t.Fatalf("back to the mild city: weather = %+v, householdAdvice = %+v", got.Weather, got.HouseholdAdvice)
	}
}

// 屋外の寒さの助言（weather-advice タスク 8.3）を、本番と同じプロバイダと規則で、実際の DB に通して確かめる。
// 種類の「冬は室内で管理する」と世帯の半球が、植物の情報（Subject）として読まれることも確かめる。
func TestWeatherAdvice_ColdWithDatabase(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	seedSpecies(t, pool)
	registry, err := advisor.NewRegistry(advisor.Weather{Rules: advisor.DefaultWeatherRules})
	if err != nil {
		t.Fatal(err)
	}
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	alice := createUser(t, pool, "uid-alice")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var v uuid.UUID
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	h := id(`INSERT INTO households (name, region_prefecture, region_city, weather_status, weather_lat, weather_lon)
		VALUES ('自宅', '東京都', '世田谷区', 'active', 35.7, 139.7) RETURNING id`)
	addMember(t, pool, h, alice, domain.RoleOwner)
	balcony := id(`INSERT INTO locations (household_id, name, is_indoor) VALUES ($1, 'ベランダ', false) RETURNING id`, h)
	living := id(`INSERT INTO locations (household_id, name, is_indoor) VALUES ($1, 'リビング', true) RETURNING id`, h)
	plant := func(name, slug string, loc uuid.UUID) {
		t.Helper()
		exec(`INSERT INTO plants (household_id, name, location_id, species_id)
			VALUES ($1, $2, $3, (SELECT id FROM species WHERE slug = NULLIF($4, '')))`, h, name, loc, slug)
	}
	plant("モンステラ", "monstera-deliciosa", balcony) // 冬は室内で管理する種類
	plant("パキラ", "pachira-glabra", balcony)       // 冬は室内で管理する種類
	plant("シェフレラ", "schefflera", balcony)         // 冬でも戸外で冬越しできる種類には出さない
	plant("名前だけの植物", "", balcony)                 // 植物マスタと紐づかない植物には出さない
	plant("ポトス", "epipremnum-aureum", living)     // 室内の植物には出さない
	forecast := func(on string, minC float64) {
		t.Helper()
		exec(`INSERT INTO weather_forecasts (grid_lat, grid_lon, forecast_date, provider, fetched_at, temp_max_c, temp_min_c)
			VALUES (35.7, 139.7, $1::date, 'open-meteo', now(), 15, $2)`, on, minC)
	}
	// coldFor は、その日の朝に日次の評価をしたあとの、今日やること一覧の寒さの助言（理由と植物名）である。なければ nil
	coldFor := func(at time.Time) (map[string]any, []string) {
		t.Helper()
		now := func() time.Time { return at }
		app.NewSuggestionService(postgres.NewSuggestionRepository(pool), registry, authz, now, discardLogger).
			EvaluateHousehold(ctx, h, advisor.TriggerDaily)
		list, err := app.NewTodayService(postgres.NewTodayRepository(pool), authz, now).List(ctx, alice, h, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list.HouseholdAdvice {
			if a.Suggestion.GroupKey == "weather:cold_outdoor" {
				var reason map[string]any
				if err := json.Unmarshal(a.Suggestion.ReasonParams, &reason); err != nil {
					t.Fatal(err)
				}
				names := []string{}
				for _, p := range a.Plants {
					names = append(names, p.Name)
				}
				return reason, names
			}
		}
		return nil, nil
	}
	jst := time.FixedZone("JST", 9*60*60)

	t.Run("秋に最低気温が10℃を下回れば、冬は室内で管理する屋外の植物をまとめて、室内に取り込む", func(t *testing.T) {
		forecast("2026-11-20", 8)
		reason, names := coldFor(time.Date(2026, 11, 20, 6, 0, 0, 0, jst))
		if !slices.Equal(names, []string{"パキラ", "モンステラ"}) || reason["tempMin"] != 8.0 || reason["threshold"] != 10.0 {
			t.Errorf("reason = %v, plants = %v", reason, names)
		}
	})
	t.Run("最低気温が10℃なら出さない", func(t *testing.T) {
		forecast("2026-11-21", 10)
		if reason, names := coldFor(time.Date(2026, 11, 21, 6, 0, 0, 0, jst)); names != nil {
			t.Errorf("reason = %v, plants = %v, want none", reason, names)
		}
	})
	t.Run("冬の期間は、寒くても冬の警告に任せて出さない", func(t *testing.T) {
		forecast("2026-12-20", 2)
		if reason, names := coldFor(time.Date(2026, 12, 20, 6, 0, 0, 0, jst)); names != nil {
			t.Errorf("reason = %v, plants = %v, want none", reason, names)
		}
	})
	t.Run("南半球の世帯では、12月は冬ではないので出す", func(t *testing.T) {
		exec(`UPDATE households SET hemisphere = 'south' WHERE id = $1`, h)
		forecast("2026-12-21", 5)
		if _, names := coldFor(time.Date(2026, 12, 21, 6, 0, 0, 0, jst)); !slices.Equal(names, []string{"パキラ", "モンステラ"}) {
			t.Errorf("plants = %v", names)
		}
	})
}

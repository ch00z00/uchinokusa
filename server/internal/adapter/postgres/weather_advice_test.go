package postgres_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/fakeweather"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/job"
)

// 天気の助言を、本番と同じプロバイダと規則で、実際の DB とジョブに通して確かめる（weather-advice タスク 4.1・4.5）。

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
	alice := createUser(t, pool, "uid-alice")

	// 地域がそろわない世帯に、屋外と室内の植物を置き、あとから市区町村を入れる
	h, err := svc.Create(ctx, alice, "自宅", ptrTo("東京都"), nil)
	if err != nil {
		t.Fatal(err)
	}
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
	plant := newPlant("ローズマリー", false)
	newPlant("モンステラ", true) // 室内の植物には、暑さの助言を作らない
	today := domain.TodayIn(time.Now(), "Asia/Tokyo")
	active := func() []domain.Suggestion {
		t.Helper()
		got, err := suggestionRepo.ListActive(ctx, h.ID, today)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	status := func(id uuid.UUID) string {
		t.Helper()
		var st string
		if err := pool.QueryRow(ctx, `SELECT status FROM suggestions WHERE id = $1`, id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		return st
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

	// 1. 市区町村を入れると、地点が決まり、予報を取って、その場で屋外の植物に暑さの助言を作る（要件7-8）
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	got := active()
	if len(got) != 1 {
		t.Fatalf("after the point was resolved: suggestions = %+v, want one heat advice for the outdoor plant", got)
	}
	s := got[0]
	if s.ProviderID != advisor.WeatherAdvisorID || s.PlantID != plant || s.MessageKey != "weather.heat_outdoor" ||
		s.ValidFrom != today || s.ValidUntil != today {
		t.Fatalf("after the point was resolved: suggestion = %+v", s)
	}
	var reason map[string]float64
	if err := json.Unmarshal(s.ReasonParams, &reason); err != nil || reason["tempMax"] != 36 || reason["threshold"] != 35 {
		t.Fatalf("after the point was resolved: reason params = %s (%v)", s.ReasonParams, err)
	}
	heat := s.ID
	// 今日やること一覧には、今日の天気と、タスクに結びつかない助言として出る（タスク 5.1）
	list, err := app.NewTodayService(postgres.NewTodayRepository(pool), authz, time.Now).List(ctx, alice, h.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if list.Weather == nil || list.Weather.Label != "東京都 世田谷区" || *list.Weather.Day.TempMaxC != 36 || list.Weather.Stale ||
		len(list.PlantAdvice) != 1 || list.PlantAdvice[0].Suggestion.ID != heat || list.PlantAdvice[0].PlantName != "ローズマリー" {
		t.Fatalf("today list: weather = %+v, plantAdvice = %+v", list.Weather, list.PlantAdvice)
	}

	// 2. 天気の取得のジョブで予報が変わり、出さなくなったら、今日の助言を撤回する。変更はほかのメンバーに知らせる
	w := watchChanges(t, pool)
	assertChanges(t, w, func() []change {
		setMaxAndFetch(20)
		return []change{
			{h.ID, domain.ChangeWeather, h.ID, domain.ChangeUpdated, uuid.Nil},
			{h.ID, domain.ChangeSuggestion, heat, domain.ChangeUpdated, plant},
		}
	})
	if st := status(heat); st != "expired" || len(active()) != 0 {
		t.Fatalf("after the forecast cooled down: status = %s, active = %+v", st, active())
	}

	// 3. また暑くなれば、同じ助言を未回答に戻す
	setMaxAndFetch(36)
	if st := status(heat); st != "pending" {
		t.Fatalf("after the forecast heated up again: status = %s", st)
	}

	// 4. 日次のジョブで、同じ予報なら増えも消えもしない。日が変わって期限が切れた助言は、日次のジョブが作り直す
	// （ここでは、期限切れを直接 expired にしてまねる）
	runJob(daily)
	if got := active(); len(got) != 1 || got[0].ID != heat {
		t.Fatalf("after the daily job: suggestions = %+v", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE suggestions SET status = 'expired' WHERE id = $1`, heat); err != nil {
		t.Fatal(err)
	}
	runJob(daily)
	if st := status(heat); st != "pending" {
		t.Fatalf("after the daily job on an expired advice: status = %s", st)
	}

	// 5. 市区町村を消すと、地点がなくなり、天気の助言を撤回する（要件1-5）。入れ直せば戻る
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("")); err != nil {
		t.Fatal(err)
	}
	if st := status(heat); st != "expired" {
		t.Fatalf("after the city was cleared: status = %s", st)
	}
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	if st := status(heat); st != "pending" {
		t.Fatalf("after the city was set again: status = %s", st)
	}

	// 6. 見送ったら、予報が変わって戻っても、日次のジョブでも、その日のうちに同じ助言を示さない（要件7-6）
	if _, err := suggestions.Dismiss(ctx, alice, heat); err != nil {
		t.Fatal(err)
	}
	setMaxAndFetch(20)
	setMaxAndFetch(37)
	runJob(daily)
	if st := status(heat); st != "dismissed" || len(active()) != 0 {
		t.Fatalf("after the dismissal: status = %s, active = %+v", st, active())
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
	if got := list(); got.Weather == nil || len(got.PlantAdvice) != 0 {
		t.Fatalf("mild city: weather = %+v, plantAdvice = %+v", got.Weather, got.PlantAdvice)
	}
	// あつい市にすると、暑い日の予報になり、屋外の植物に暑さの助言が出る
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("沖縄県"), ptrTo(fakeweather.HotCity)); err != nil {
		t.Fatal(err)
	}
	got := list()
	if got.Weather == nil || got.Weather.Label != "沖縄県 "+fakeweather.HotCity || *got.Weather.Day.TempMaxC != fakeweather.HotMaxC ||
		len(got.PlantAdvice) != 1 || got.PlantAdvice[0].Suggestion.MessageKey != "weather.heat_outdoor" {
		t.Fatalf("hot city: weather = %+v, plantAdvice = %+v", got.Weather, got.PlantAdvice)
	}
	// ふつうの市区町村に戻すと、助言は撤回される
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	if got := list(); got.Weather == nil || len(got.PlantAdvice) != 0 {
		t.Fatalf("back to the mild city: weather = %+v, plantAdvice = %+v", got.Weather, got.PlantAdvice)
	}
}

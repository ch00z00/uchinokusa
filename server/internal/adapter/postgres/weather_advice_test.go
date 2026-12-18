package postgres_test

import (
	"context"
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
)

// 天気の助言の作り直しと撤回を、実際の DB で通して確かめる（weather-advice タスク 4.1）。
// 規則は 4.2〜4.4 で作るので、ここでは仮のプロバイダ（今日の最高気温が30℃を超えたら出す）を使う。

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

// testHeatAdvisor は、今日の最高気温が30℃を超えたら、植物に1件の情報を出す仮のプロバイダである。
type testHeatAdvisor struct{}

func (testHeatAdvisor) ID() string { return "weather.v1" }
func (testHeatAdvisor) Triggers() []advisor.Trigger {
	return []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerWeatherUpdated}
}

func (testHeatAdvisor) Advise(_ context.Context, in advisor.Context) ([]advisor.Proposal, error) {
	if in.Forecast == nil {
		return nil, nil
	}
	day, ok := in.Forecast.Day(in.Today)
	if !ok || day.TempMaxC == nil || *day.TempMaxC <= 30 {
		return nil, nil
	}
	return []advisor.Proposal{{
		Kind: domain.SuggestionDo, Action: domain.SuggestionInfo, MessageKey: "weather.heat", ReasonKey: "weather.heat.reason",
		ReasonParams: map[string]any{"tempMax": *day.TempMaxC},
		ValidFrom:    in.Today, ValidUntil: in.Today,
		DedupeKey: "weather:heat_outdoor:" + in.Plant.ID.String() + ":-:" + in.Today.String(),
	}}, nil
}

func TestWeatherAdvice_WithDatabase(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	households := postgres.NewHouseholdRepository(pool)
	suggestionRepo := postgres.NewSuggestionRepository(pool)
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	registry, err := advisor.NewRegistry(advisor.Repotting{}, testHeatAdvisor{})
	if err != nil {
		t.Fatal(err)
	}
	suggestions := app.NewSuggestionService(suggestionRepo, registry, authz, time.Now, discardLogger)
	provider := &heatProvider{Provider: fakeweather.New(time.Now), maxC: 33}
	updater := app.NewWeatherUpdater(postgres.NewWeatherRepository(pool), provider, suggestions, time.Now, discardLogger)
	places := app.NewHouseholdPlaceResolver(households, provider, updater, suggestions, discardLogger)
	svc := app.NewHouseholdService(households, authz, places)
	alice := createUser(t, pool, "uid-alice")

	// 地域がそろわない世帯に植物を置き、あとから市区町村を入れる
	h, err := svc.Create(ctx, alice, "自宅", ptrTo("東京都"), nil)
	if err != nil {
		t.Fatal(err)
	}
	var plant uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO plants (household_id, name) VALUES ($1, 'モンステラ') RETURNING id`, h.ID).Scan(&plant); err != nil {
		t.Fatal(err)
	}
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

	// 1. 市区町村を入れると、地点が決まり、予報を取って、その場で天気の助言を作る（要件7-8）
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("世田谷区")); err != nil {
		t.Fatal(err)
	}
	got := active()
	if len(got) != 1 || got[0].ProviderID != "weather.v1" || got[0].PlantID != plant || got[0].ValidFrom != today {
		t.Fatalf("after the point was resolved: suggestions = %+v", got)
	}
	heat := got[0].ID

	// 2. 予報が変わって出さなくなったら、今日の助言を撤回する。変更はほかのメンバーに知らせる
	w := watchChanges(t, pool)
	provider.setMax(20)
	assertChanges(t, w, func() []change {
		if _, err := updater.Update(ctx, []domain.GridPoint{fakeweather.Point}); err != nil {
			t.Fatal(err)
		}
		return []change{
			{h.ID, domain.ChangeWeather, h.ID, domain.ChangeUpdated, uuid.Nil},
			{h.ID, domain.ChangeSuggestion, heat, domain.ChangeUpdated, plant},
		}
	})
	if st := status(heat); st != "expired" || len(active()) != 0 {
		t.Fatalf("after the forecast cooled down: status = %s, active = %+v", st, active())
	}

	// 3. また暑くなれば、同じ助言を未回答に戻す
	provider.setMax(34)
	if _, err := updater.Update(ctx, []domain.GridPoint{fakeweather.Point}); err != nil {
		t.Fatal(err)
	}
	if st := status(heat); st != "pending" {
		t.Fatalf("after the forecast heated up again: status = %s", st)
	}

	// 4. 日次の評価で、同じ予報なら増えも消えもしない
	suggestions.EvaluateHousehold(ctx, h.ID, advisor.TriggerDaily)
	if got := active(); len(got) != 1 || got[0].ID != heat {
		t.Fatalf("after the daily evaluation: suggestions = %+v", got)
	}

	// 5. 市区町村を消すと、地点がなくなり、天気の助言を撤回する（要件1-5）
	if _, err := svc.Update(ctx, alice, h.ID, nil, ptrTo("東京都"), ptrTo("")); err != nil {
		t.Fatal(err)
	}
	if st := status(heat); st != "expired" {
		t.Errorf("after the city was cleared: status = %s", st)
	}
}

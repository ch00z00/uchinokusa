package postgres_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/fakeweather"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/job"
)

// 天気の取得のジョブを、実際の DB と偽物の提供元で動かす（weather-advice タスク 2.4）。

// countingProvider は、予報の問い合わせの回数と、渡された地点を数える提供元である。
type countingProvider struct {
	*fakeweather.Provider
	mu    sync.Mutex
	calls [][]domain.GridPoint
}

func (p *countingProvider) Forecasts(ctx context.Context, points []domain.GridPoint, days int) ([]domain.Forecast, []domain.GridPoint, error) {
	p.mu.Lock()
	p.calls = append(p.calls, slices.Clone(points))
	p.mu.Unlock()
	return p.Provider.Forecasts(ctx, points, days)
}

func (p *countingProvider) forecastCalls() [][]domain.GridPoint {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.calls)
}

func TestWeatherFetch_WithDatabase(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	households := postgres.NewHouseholdRepository(pool)
	weather := postgres.NewWeatherRepository(pool)
	provider := &countingProvider{Provider: fakeweather.New(time.Now)}
	updater := app.NewWeatherUpdater(weather, provider, nil, time.Now, discardLogger)
	resolver := app.NewHouseholdPlaceResolver(households, provider, updater, nil, discardLogger)
	fetch := job.NewWeatherFetch(resolver, weather, updater, discardLogger)
	runner, err := job.NewRunner(postgres.NewJobLocker(pool, discardLogger), discardLogger, time.Now, fetch)
	if err != nil {
		t.Fatal(err)
	}
	alice := createUser(t, pool, "uid-alice")

	// 同じ地点になる2つの世帯（保存先で直接作るので、前に問い合わせられなかったときと同じく pending のまま）と、
	// 地域がそろっていない世帯
	var ids []uuid.UUID
	for _, city := range []string{"世田谷区", "目黒区"} {
		h, err := households.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: city, Region: domain.Region{Prefecture: "東京都", City: city}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, h.ID)
	}
	if _, err := households.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "未設定", Region: domain.Region{Prefecture: "東京都"}}); err != nil {
		t.Fatal(err)
	}
	// どの世帯も使っていない地点の古い予報（消える）
	unused := domain.GridPoint{Lat: 43.1, Lon: 141.4}
	if _, _, err := weather.Replace(ctx, testForecast(unused, updater.Today(), 3)); err != nil {
		t.Fatal(err)
	}

	w := watchChanges(t, pool)

	// 1回め：pending の世帯の位置を引き、同じ地点の予報を1回の問い合わせで取って、両方の世帯に知らせる
	assertChanges(t, w, func() []change {
		rep, err := runner.Run(ctx, "weather-fetch")
		if err != nil || rep.Skipped || rep.Result != (job.Result{Processed: 1}) {
			t.Errorf("first run = %+v, %v", rep, err)
		}
		return []change{
			{ids[0], domain.ChangeHousehold, ids[0], domain.ChangeUpdated, uuid.Nil},
			{ids[1], domain.ChangeHousehold, ids[1], domain.ChangeUpdated, uuid.Nil},
			{ids[0], domain.ChangeWeather, ids[0], domain.ChangeUpdated, uuid.Nil},
			{ids[1], domain.ChangeWeather, ids[1], domain.ChangeUpdated, uuid.Nil},
		}
	})
	if calls := provider.forecastCalls(); len(calls) != 1 || !slices.Equal(calls[0], []domain.GridPoint{fakeweather.Point}) {
		t.Errorf("forecast calls = %v, want one call for %v", calls, fakeweather.Point)
	}
	first, ok, err := weather.Forecast(ctx, fakeweather.Point)
	if err != nil || !ok || len(first.Days) != app.ForecastDays || first.Days[0].Date != updater.Today() {
		t.Fatalf("forecast = %+v, %v, %v", first, ok, err)
	}
	if _, ok, _ := weather.Forecast(ctx, unused); ok {
		t.Error("forecast of an unused point was not pruned")
	}

	// 2回め（同時に2つ起動）：予報は同じなので、保存し直しても知らせず、結果も変わらない
	assertChanges(t, w, func() []change {
		var wg sync.WaitGroup
		reports := make([]job.Report, 2)
		for n := range reports {
			wg.Go(func() {
				rep, err := runner.Run(ctx, "weather-fetch")
				if err != nil {
					t.Error(err)
				}
				reports[n] = rep
			})
		}
		wg.Wait()
		for _, rep := range reports {
			if !rep.Skipped && rep.Result != (job.Result{Processed: 1}) {
				t.Errorf("second run = %+v", rep)
			}
		}
		return []change{}
	})
	again, _, err := weather.Forecast(ctx, fakeweather.Point)
	if err != nil || !again.SameFrom(first, updater.Today(), app.ForecastDays) {
		t.Errorf("forecast changed after re-run: %+v", again)
	}
	list, err := households.ListByUser(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range list {
		want := domain.WeatherActive
		if h.Region.City == "" {
			want = domain.WeatherRegionIncomplete
		}
		if h.WeatherStatus != want {
			t.Errorf("%s: status = %q, want %q", h.Name, h.WeatherStatus, want)
		}
	}
}

// 提供元が使えなくても、前の予報が残り、ジョブは失敗の件数を返して終わる（要件2-4・9-1）。
func TestWeatherFetch_KeepsPreviousForecastWhenProviderFails(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	households := postgres.NewHouseholdRepository(pool)
	weather := postgres.NewWeatherRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	h, err := households.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: setagaya})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := households.SetWeatherPlace(ctx, h.ID, setagaya, domain.WeatherActive, &tokyo); err != nil {
		t.Fatal(err)
	}
	updater := app.NewWeatherUpdater(weather, failingForecasts{fakeweather.New(time.Now)}, nil, time.Now, discardLogger)
	before := testForecast(tokyo, updater.Today(), 3)
	if _, _, err := weather.Replace(ctx, before); err != nil {
		t.Fatal(err)
	}

	resolver := app.NewHouseholdPlaceResolver(households, fakeweather.New(time.Now), updater, nil, discardLogger)
	res, err := job.NewWeatherFetch(resolver, weather, updater, discardLogger).Run(ctx)
	if err != nil || res != (job.Result{Failed: 1}) {
		t.Errorf("Run() = %+v, %v", res, err)
	}
	got, ok, err := weather.Forecast(ctx, tokyo)
	if err != nil || !ok || !got.SameFrom(before, updater.Today(), 3) {
		t.Errorf("forecast = %+v, %v, %v, want the previous one", got, ok, err)
	}
}

// failingForecasts は、どの地点の予報も取れない提供元である。
type failingForecasts struct{ *fakeweather.Provider }

func (failingForecasts) Forecasts(_ context.Context, points []domain.GridPoint, _ int) ([]domain.Forecast, []domain.GridPoint, error) {
	return nil, points, nil
}

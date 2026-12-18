package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

var (
	tokyoPoint = domain.GridPoint{Lat: 35.7, Lon: 139.7}
	osakaPoint = domain.GridPoint{Lat: 34.7, Lon: 135.5}
	// 日本時間の 2026-12-17 の朝（UTC では前の日の夜）
	weatherNow = time.Date(2026, 12, 16, 22, 0, 0, 0, time.UTC)
	dec17      = civil.Date{Year: 2026, Month: 12, Day: 17}
)

func temp(v float64) *float64 { return &v }

// forecastOf は、from から days 日分の、最低気温が minC の予報である。
func forecastOf(p domain.GridPoint, from civil.Date, days int, minC float64) domain.Forecast {
	f := domain.Forecast{Point: p, Provider: "fake", FetchedAt: weatherNow}
	for i := range days {
		f.Days = append(f.Days, domain.WeatherDay{Date: from.AddDays(i), TempMinC: temp(minC)})
	}
	return f
}

// forecastProvider は、Forecasts の結果を決める app.WeatherProvider の偽物である。
type forecastProvider struct {
	forecasts map[domain.GridPoint]domain.Forecast // ない地点は failed にする
	err       error
	calls     [][]domain.GridPoint
	days      []int
}

func (p *forecastProvider) Name() string { return "fake" }

func (p *forecastProvider) ResolvePlace(context.Context, domain.Region) (domain.GridPoint, bool, error) {
	return domain.GridPoint{}, false, nil
}

func (p *forecastProvider) Forecasts(_ context.Context, points []domain.GridPoint, days int) ([]domain.Forecast, []domain.GridPoint, error) {
	p.calls = append(p.calls, points)
	p.days = append(p.days, days)
	if p.err != nil {
		return nil, nil, p.err
	}
	var got []domain.Forecast
	var failed []domain.GridPoint
	for _, pt := range points {
		if f, ok := p.forecasts[pt]; ok {
			got = append(got, f)
		} else {
			failed = append(failed, pt)
		}
	}
	return got, failed, nil
}

// fakeForecasts は、app.ForecastRepository の偽物である。地点ごとに予報を持つ。
type fakeForecasts struct {
	stored     map[domain.GridPoint]domain.Forecast
	replaceErr error
	notifyErr  error
	readErr    error
	replaced   []domain.GridPoint
	notified   []domain.GridPoint
	households map[domain.GridPoint][]uuid.UUID // NotifyChanged が返す、地点の世帯
}

func newFakeForecasts() *fakeForecasts {
	return &fakeForecasts{stored: map[domain.GridPoint]domain.Forecast{}}
}

func (f *fakeForecasts) Forecast(_ context.Context, p domain.GridPoint) (domain.Forecast, bool, error) {
	if f.readErr != nil {
		return domain.Forecast{}, false, f.readErr
	}
	got, ok := f.stored[p]
	return got, ok, nil
}

func (f *fakeForecasts) Replace(_ context.Context, fc domain.Forecast) (domain.Forecast, domain.Forecast, error) {
	f.replaced = append(f.replaced, fc.Point)
	if f.replaceErr != nil {
		return domain.Forecast{}, domain.Forecast{}, f.replaceErr
	}
	prev := f.stored[fc.Point]
	f.stored[fc.Point] = fc
	return prev, fc, nil
}

func (f *fakeForecasts) NotifyChanged(_ context.Context, p domain.GridPoint) ([]uuid.UUID, error) {
	f.notified = append(f.notified, p)
	if f.notifyErr != nil {
		return nil, f.notifyErr
	}
	return f.households[p], nil
}

func newUpdater(repo *fakeForecasts, provider *forecastProvider) *app.WeatherUpdater {
	return app.NewWeatherUpdater(repo, provider, nil, func() time.Time { return weatherNow }, discardLogger)
}

// 今日・明日の予報が変わった地点の世帯の植物を、weather_updated で評価する（weather-advice 要件7-8）。
func TestWeatherUpdater_UpdateEvaluatesAdvice(t *testing.T) {
	t.Parallel()
	h1, h2, h3 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())

	t.Run("予報が変わった地点の世帯を評価する", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.households = map[domain.GridPoint][]uuid.UUID{tokyoPoint: {h1, h2}, osakaPoint: {h3}}
		// 大阪は前と同じ予報
		repo.stored[osakaPoint] = forecastOf(osakaPoint, dec17, 3, 7)
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{
			tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5),
			osakaPoint: forecastOf(osakaPoint, dec17, 3, 7),
		}}
		advice := &fakeWeatherAdvice{}
		if _, err := app.NewWeatherUpdater(repo, provider, advice, func() time.Time { return weatherNow }, discardLogger).
			Update(t.Context(), []domain.GridPoint{tokyoPoint, osakaPoint}); err != nil {
			t.Fatal(err)
		}
		want := []string{"evaluate:" + h1.String() + ":weather_updated", "evaluate:" + h2.String() + ":weather_updated"}
		if !slices.Equal(advice.calls, want) {
			t.Errorf("calls = %v, want %v", advice.calls, want)
		}
	})

	t.Run("知らせるのに失敗した地点の世帯は評価しない", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.households = map[domain.GridPoint][]uuid.UUID{tokyoPoint: {h1}}
		repo.notifyErr = errors.New("db down")
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5)}}
		advice := &fakeWeatherAdvice{}
		app.NewWeatherUpdater(repo, provider, advice, func() time.Time { return weatherNow }, discardLogger).
			Update(t.Context(), []domain.GridPoint{tokyoPoint})
		if len(advice.calls) != 0 {
			t.Errorf("calls = %v, want none", advice.calls)
		}
	})
}

func TestWeatherUpdater_Today(t *testing.T) {
	t.Parallel()
	// 予報は日本時間の日付で持つので、今日も日本時間で決める
	if got := newUpdater(newFakeForecasts(), &forecastProvider{}).Today(); got != dec17 {
		t.Errorf("Today() = %v, want %v", got, dec17)
	}
}

func TestWeatherUpdater_Update(t *testing.T) {
	t.Parallel()

	t.Run("地点の予報をまとめて取って保存し、新しい予報の地点に知らせる", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{
			tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5),
			osakaPoint: forecastOf(osakaPoint, dec17, 3, 7),
		}}
		got, err := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint, osakaPoint})
		if err != nil || got != (app.WeatherUpdate{Fetched: 2, Changed: 2}) {
			t.Errorf("Update() = %+v, %v", got, err)
		}
		// 地点は1回の呼び出しで渡し、今日から3日分を取る
		if len(provider.calls) != 1 || len(provider.calls[0]) != 2 || provider.days[0] != app.ForecastDays || app.ForecastDays != 3 {
			t.Errorf("provider calls = %v, days = %v", provider.calls, provider.days)
		}
		if !slices.Equal(repo.notified, []domain.GridPoint{tokyoPoint, osakaPoint}) {
			t.Errorf("notified = %v", repo.notified)
		}
	})

	t.Run("今日・明日の予報が前と同じなら、知らせない", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.stored[tokyoPoint] = forecastOf(tokyoPoint, dec17, 3, 5)
		// 明後日だけが変わった
		next := forecastOf(tokyoPoint, dec17, 3, 5)
		next.Days[2].TempMinC = temp(-1)
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: next}}
		got, err := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint})
		if err != nil || got != (app.WeatherUpdate{Fetched: 1}) {
			t.Errorf("Update() = %+v, %v", got, err)
		}
		if len(repo.notified) != 0 {
			t.Errorf("notified = %v, want none", repo.notified)
		}
		if repo.stored[tokyoPoint].Days[2].TempMinC == nil || *repo.stored[tokyoPoint].Days[2].TempMinC != -1 {
			t.Error("forecast was not replaced")
		}
	})

	t.Run("明日の予報が変われば、知らせる", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.stored[tokyoPoint] = forecastOf(tokyoPoint, dec17, 3, 5)
		next := forecastOf(tokyoPoint, dec17, 3, 5)
		next.Days[1].TempMinC = temp(-1)
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: next}}
		got, err := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint})
		if err != nil || got != (app.WeatherUpdate{Fetched: 1, Changed: 1}) {
			t.Errorf("Update() = %+v, %v", got, err)
		}
	})

	t.Run("日が変わって、前の予報に今日・明日がそろわなければ、知らせる", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		// 前の予報は2日前に取った（明日の分がない）
		repo.stored[tokyoPoint] = forecastOf(tokyoPoint, dec17.AddDays(-2), 3, 5)
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5)}}
		got, _ := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint})
		if got.Changed != 1 {
			t.Errorf("Update() = %+v, want changed", got)
		}
	})

	t.Run("取得できなかった地点は、前の予報を残して失敗に数える", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		before := forecastOf(osakaPoint, dec17, 3, 7)
		repo.stored[osakaPoint] = before
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5)}}
		got, err := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint, osakaPoint})
		if err != nil || got != (app.WeatherUpdate{Fetched: 1, Failed: 1, Changed: 1}) {
			t.Errorf("Update() = %+v, %v", got, err)
		}
		if !slices.Equal(repo.replaced, []domain.GridPoint{tokyoPoint}) || !repo.stored[osakaPoint].SameFrom(before, dec17, 3) {
			t.Errorf("replaced = %v, osaka = %+v", repo.replaced, repo.stored[osakaPoint])
		}
	})

	t.Run("保存に失敗した地点は失敗に数え、ほかの地点を続ける", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.replaceErr = errors.New("db down")
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{
			tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5),
			osakaPoint: forecastOf(osakaPoint, dec17, 3, 7),
		}}
		got, err := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint, osakaPoint})
		if err != nil || got != (app.WeatherUpdate{Failed: 2}) {
			t.Errorf("Update() = %+v, %v", got, err)
		}
		if len(repo.replaced) != 2 || len(repo.notified) != 0 {
			t.Errorf("replaced = %v, notified = %v", repo.replaced, repo.notified)
		}
	})

	t.Run("知らせるのに失敗しても、保存した予報は取得できたと数える", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.notifyErr = errors.New("db down")
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5)}}
		got, err := newUpdater(repo, provider).Update(t.Context(), []domain.GridPoint{tokyoPoint})
		if err != nil || got != (app.WeatherUpdate{Fetched: 1}) {
			t.Errorf("Update() = %+v, %v", got, err)
		}
	})

	t.Run("地点がなければ、提供元を呼ばない", func(t *testing.T) {
		t.Parallel()
		provider := &forecastProvider{}
		got, err := newUpdater(newFakeForecasts(), provider).Update(t.Context(), nil)
		if err != nil || got != (app.WeatherUpdate{}) || len(provider.calls) != 0 {
			t.Errorf("Update() = %+v, %v, calls = %v", got, err, provider.calls)
		}
	})

	t.Run("提供元が続けられないときは、エラーを返す", func(t *testing.T) {
		t.Parallel()
		provider := &forecastProvider{err: context.Canceled}
		if _, err := newUpdater(newFakeForecasts(), provider).Update(t.Context(), []domain.GridPoint{tokyoPoint}); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})
}

func TestWeatherUpdater_FetchIfMissing(t *testing.T) {
	t.Parallel()

	t.Run("今日の予報がなければ、その地点だけを取る", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5)}}
		newUpdater(repo, provider).FetchIfMissing(t.Context(), tokyoPoint)
		if len(provider.calls) != 1 || !slices.Equal(provider.calls[0], []domain.GridPoint{tokyoPoint}) {
			t.Errorf("provider calls = %v", provider.calls)
		}
		if !slices.Equal(repo.notified, []domain.GridPoint{tokyoPoint}) {
			t.Errorf("notified = %v", repo.notified)
		}
	})

	t.Run("保存済みの予報が古く、今日の分がなければ取る", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.stored[tokyoPoint] = forecastOf(tokyoPoint, dec17.AddDays(-3), 3, 5)
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{tokyoPoint: forecastOf(tokyoPoint, dec17, 3, 5)}}
		newUpdater(repo, provider).FetchIfMissing(t.Context(), tokyoPoint)
		if len(provider.calls) != 1 {
			t.Errorf("provider calls = %v", provider.calls)
		}
	})

	t.Run("同じ地点のほかの世帯の予報に今日の分があれば、取らない", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.stored[tokyoPoint] = forecastOf(tokyoPoint, dec17.AddDays(-1), 3, 5)
		provider := &forecastProvider{}
		newUpdater(repo, provider).FetchIfMissing(t.Context(), tokyoPoint)
		if len(provider.calls) != 0 {
			t.Errorf("provider calls = %v, want none", provider.calls)
		}
	})

	t.Run("保存済みの予報を読めなければ、取りに行く", func(t *testing.T) {
		t.Parallel()
		repo := newFakeForecasts()
		repo.readErr = errors.New("db down")
		provider := &forecastProvider{forecasts: map[domain.GridPoint]domain.Forecast{}}
		newUpdater(repo, provider).FetchIfMissing(t.Context(), tokyoPoint)
		if len(provider.calls) != 1 {
			t.Errorf("provider calls = %v", provider.calls)
		}
	})
}

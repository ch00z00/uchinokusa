package job_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/job"
)

// weatherSteps は、ジョブが呼んだ順番を記録する。
type weatherSteps struct{ calls []string }

type fakePendingPlaces struct {
	steps   *weatherSteps
	summary app.PlaceSummary
	err     error
	limit   int
}

func (f *fakePendingPlaces) ResolvePending(_ context.Context, limit int) (app.PlaceSummary, error) {
	f.steps.calls = append(f.steps.calls, "resolve")
	f.limit = limit
	return f.summary, f.err
}

type fakeWeatherPoints struct {
	steps     *weatherSteps
	points    []domain.GridPoint
	pointsErr error
	pruneErr  error
	before    civil.Date
}

func (f *fakeWeatherPoints) Points(context.Context) ([]domain.GridPoint, error) {
	f.steps.calls = append(f.steps.calls, "points")
	return f.points, f.pointsErr
}

func (f *fakeWeatherPoints) Prune(_ context.Context, before civil.Date) (int64, error) {
	f.steps.calls = append(f.steps.calls, "prune")
	f.before = before
	return 3, f.pruneErr
}

type fakeForecastUpdater struct {
	steps  *weatherSteps
	result app.WeatherUpdate
	err    error
	points []domain.GridPoint
}

func (f *fakeForecastUpdater) Update(_ context.Context, points []domain.GridPoint) (app.WeatherUpdate, error) {
	f.steps.calls = append(f.steps.calls, "update")
	f.points = points
	return f.result, f.err
}

func (f *fakeForecastUpdater) Today() civil.Date { return civil.Date{Year: 2026, Month: 12, Day: 17} }

type weatherFixture struct {
	steps   *weatherSteps
	places  *fakePendingPlaces
	points  *fakeWeatherPoints
	updates *fakeForecastUpdater
	logs    *bytes.Buffer
	job     *job.WeatherFetch
}

func newWeatherFixture() weatherFixture {
	steps := &weatherSteps{}
	f := weatherFixture{
		steps:   steps,
		places:  &fakePendingPlaces{steps: steps},
		points:  &fakeWeatherPoints{steps: steps, points: []domain.GridPoint{{Lat: 35.7, Lon: 139.7}, {Lat: 34.7, Lon: 135.5}}},
		updates: &fakeForecastUpdater{steps: steps},
		logs:    &bytes.Buffer{},
	}
	logger := slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f.job = job.NewWeatherFetch(f.places, f.points, f.updates, logger)
	return f
}

func TestWeatherFetch_Run(t *testing.T) {
	t.Parallel()

	t.Run("位置を引き、地点の予報をまとめて取り、古い予報を消す", func(t *testing.T) {
		t.Parallel()
		f := newWeatherFixture()
		f.places.summary = app.PlaceSummary{Resolved: 1, Failed: 1}
		f.updates.result = app.WeatherUpdate{Fetched: 1, Failed: 1, Changed: 1}

		if got := f.job.Name(); got != "weather-fetch" {
			t.Errorf("Name() = %q", got)
		}
		res, err := f.job.Run(t.Context())
		// 処理件数は取得した地点、失敗の件数は取れなかった地点と引けなかった世帯
		if err != nil || res != (job.Result{Processed: 1, Failed: 2}) {
			t.Errorf("Run() = %+v, %v", res, err)
		}
		// 位置を引いてから地点を読むので、引けたばかりの世帯の地点も、同じ実行で取る
		if want := []string{"resolve", "points", "update", "prune"}; !slices.Equal(f.steps.calls, want) {
			t.Errorf("calls = %v, want %v", f.steps.calls, want)
		}
		if f.places.limit != 100 {
			t.Errorf("resolve limit = %d, want 100", f.places.limit)
		}
		if !slices.Equal(f.updates.points, f.points.points) {
			t.Errorf("updated points = %v", f.updates.points)
		}
		// 今日より前の日の予報を消す
		if f.points.before != (civil.Date{Year: 2026, Month: 12, Day: 17}) {
			t.Errorf("prune before = %v", f.points.before)
		}
		if strings.Contains(f.logs.String(), "level=ERROR") {
			t.Errorf("logs = %s", f.logs)
		}
	})

	t.Run("すべての地点で失敗したら、エラーのレベルでログに出す（前の予報は残る）", func(t *testing.T) {
		t.Parallel()
		f := newWeatherFixture()
		f.updates.result = app.WeatherUpdate{Failed: 2}
		res, err := f.job.Run(t.Context())
		if err != nil || res != (job.Result{Failed: 2}) {
			t.Errorf("Run() = %+v, %v", res, err)
		}
		if !strings.Contains(f.logs.String(), "level=ERROR") || !strings.Contains(f.logs.String(), "points=2") {
			t.Errorf("logs = %s, want an error with the number of points", f.logs)
		}
		if !slices.Contains(f.steps.calls, "prune") {
			t.Errorf("calls = %v, want prune", f.steps.calls)
		}
	})

	t.Run("地点がなければ、失敗のログは出さない", func(t *testing.T) {
		t.Parallel()
		f := newWeatherFixture()
		f.points.points = nil
		if _, err := f.job.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(f.logs.String(), "level=ERROR") {
			t.Errorf("logs = %s", f.logs)
		}
	})

	errDB := errors.New("db down")
	failures := []struct {
		name  string
		setup func(f weatherFixture)
		calls []string
	}{
		{"世帯を読めない", func(f weatherFixture) { f.places.err = errDB }, []string{"resolve"}},
		{"地点を読めない", func(f weatherFixture) { f.points.pointsErr = errDB }, []string{"resolve", "points"}},
		{"取得を続けられない", func(f weatherFixture) { f.updates.err = errDB }, []string{"resolve", "points", "update"}},
		{"古い予報を消せない", func(f weatherFixture) { f.points.pruneErr = errDB }, []string{"resolve", "points", "update", "prune"}},
	}
	for _, tt := range failures {
		t.Run(tt.name+"ときはエラーを返す", func(t *testing.T) {
			t.Parallel()
			f := newWeatherFixture()
			tt.setup(f)
			if _, err := f.job.Run(t.Context()); !errors.Is(err, errDB) {
				t.Errorf("err = %v, want %v", err, errDB)
			}
			if !slices.Equal(f.steps.calls, tt.calls) {
				t.Errorf("calls = %v, want %v", f.steps.calls, tt.calls)
			}
		})
	}
}

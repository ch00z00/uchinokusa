package job

import (
	"context"
	"fmt"
	"log/slog"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// pendingLimit は、1回の実行で位置を引き直す世帯の数の上限である（提供元への問い合わせを一度に増やしすぎない）。
const pendingLimit = 100

// PendingPlaces は、引き直しを待っている世帯の位置を引く（実装は app.HouseholdPlaceResolver）。
type PendingPlaces interface {
	ResolvePending(ctx context.Context, limit int) (app.PlaceSummary, error)
}

// WeatherPoints は、天気の地点と予報の保存先である（実装は postgres.WeatherRepository）。
type WeatherPoints interface {
	// Points は、位置がある世帯の、重複のない地点の一覧を返す。
	Points(ctx context.Context) ([]domain.GridPoint, error)
	// Prune は、before より前の日の予報と、どの世帯も使っていない地点の予報を消す。
	Prune(ctx context.Context, before civil.Date) (int64, error)
}

// ForecastUpdater は、地点の予報を取って保存する（実装は app.WeatherUpdater）。
type ForecastUpdater interface {
	Update(ctx context.Context, points []domain.GridPoint) (app.WeatherUpdate, error)
	// Today は、予報の日付での今日（日本時間）である。
	Today() civil.Date
}

// WeatherFetch は、世帯の地点の天気予報を、定期的にまとめて取って保存するジョブである（weather-advice 要件2-1）。
// 1日に4回（日本時間の 4:30・10:30・16:30・22:30）。朝の回は、日次の助言（daily-advice）より前にする。
type WeatherFetch struct {
	places    PendingPlaces
	points    WeatherPoints
	forecasts ForecastUpdater
	logger    *slog.Logger
}

func NewWeatherFetch(places PendingPlaces, points WeatherPoints, forecasts ForecastUpdater, logger *slog.Logger) *WeatherFetch {
	return &WeatherFetch{places: places, points: points, forecasts: forecasts, logger: logger}
}

func (w *WeatherFetch) Name() string { return "weather-fetch" }

// Run は、次の順に処理する。
//  1. 引き直しを待っている世帯の位置を引く（引けた世帯の地点も、この実行で取る）
//  2. 位置がある世帯の地点（同じ地点は1つ）の予報をまとめて取り、地点ごとに置き換えて保存する（要件2-5）
//  3. 今日より前の日の予報と、どの世帯も使っていない地点の予報を消す
//
// 取れなかった地点は前の予報を残し、失敗の件数に数えて次の実行に任せる（要件2-4）。
// 保存は地点ごとの置き換えなので、二重に実行しても結果は変わらない（同時の実行は Runner のロックで防ぐ）。
// 処理件数は取って保存した地点の数、失敗の件数は取れなかった地点と位置を引けなかった世帯の数である。
func (w *WeatherFetch) Run(ctx context.Context) (Result, error) {
	var res Result
	places, err := w.places.ResolvePending(ctx, pendingLimit)
	if err != nil {
		return res, fmt.Errorf("resolve pending places: %w", err)
	}
	res.Failed += places.Failed

	points, err := w.points.Points(ctx)
	if err != nil {
		return res, fmt.Errorf("list weather points: %w", err)
	}
	update, err := w.forecasts.Update(ctx, points)
	res.Processed += update.Fetched
	res.Failed += update.Failed
	if err != nil {
		return res, fmt.Errorf("update forecasts: %w", err)
	}
	if len(points) > 0 && update.Fetched == 0 {
		// 提供元が使えない。前の予報が残るので、今日やること一覧と日次の助言は動く（要件9-1）が、気づけるようにする
		w.logger.ErrorContext(ctx, "weather fetch failed for every point; previous forecasts are kept",
			slog.Int("points", len(points)), slog.Int("failed", update.Failed))
	}

	pruned, err := w.points.Prune(ctx, w.forecasts.Today())
	if err != nil {
		return res, fmt.Errorf("prune forecasts: %w", err)
	}
	w.logger.InfoContext(ctx, "weather fetched",
		slog.Int("places_resolved", places.Resolved), slog.Int("places_failed", places.Failed),
		slog.Int("points", len(points)), slog.Int("fetched", update.Fetched), slog.Int("changed", update.Changed),
		slog.Int64("pruned_rows", pruned))
	return res, nil
}

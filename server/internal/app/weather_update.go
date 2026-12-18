package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

const (
	// ForecastDays は、地点ごとに取って保存する予報の日数である（今日から3日分）。
	// 取得に失敗した日も、前の日に取った分で今日・明日の助言を作れるようにする（設計の DailyAdvice）。
	ForecastDays = 3
	// changeDays は、予報が変わったかを比べる日数である（今日・明日。助言と今日の天気に使う日）。
	changeDays = 2
)

// weatherZone は、予報の日付のタイムゾーンである。提供元に日本時間の日ごとの予報を頼むので、今日も日本時間で決める。
var weatherZone = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		panic(err)
	}
	return loc
}()

// ForecastRepository は、地点ごとの予報の保存先である（実装は adapter/postgres の WeatherRepository）。
type ForecastRepository interface {
	// Forecast は、地点の予報を返す。なければ false。
	Forecast(ctx context.Context, p domain.GridPoint) (domain.Forecast, bool, error)
	// Replace は、地点の予報を置き換えて保存し、前の予報（なければゼロ値）と、保存した（DB で丸めた）予報を返す。
	Replace(ctx context.Context, f domain.Forecast) (previous, saved domain.Forecast, err error)
	// NotifyChanged は、地点にある世帯に、天気の変更を知らせ、その世帯の ID を返す。
	NotifyChanged(ctx context.Context, p domain.GridPoint) ([]uuid.UUID, error)
}

// PointForecasts は、位置が決まった直後に、その地点の予報を取る（実装は WeatherUpdater）。
type PointForecasts interface {
	// FetchIfMissing は、地点に今日の予報が保存されていなければ取って保存する。エラーは返さない（ログに残す）。
	FetchIfMissing(ctx context.Context, p domain.GridPoint)
}

// WeatherUpdate は、予報の更新の結果である。
type WeatherUpdate struct {
	Fetched int // 取って保存した地点の数
	Failed  int // 取れなかった・保存できなかった地点の数（前の予報が残り、次の定期実行でやり直す）
	Changed int // 今日・明日の予報が前と変わり、世帯に知らせた地点の数
}

// WeatherUpdater は、地点の予報を提供元から取って保存し、今日・明日の予報が変わった地点の世帯に知らせる
// （weather-advice 要件2）。天気の取得のジョブと、位置が決まった直後の取得で使う。
type WeatherUpdater struct {
	forecasts ForecastRepository
	provider  WeatherProvider
	advice    WeatherAdvice // nil なら、予報が変わっても助言を評価しない
	now       func() time.Time
	logger    *slog.Logger
}

// WeatherAdvice は、天気の助言の評価と撤回である（実装は SuggestionService）。エラーは返さず、実装が記録する。
type WeatherAdvice interface {
	// EvaluateHousehold は、世帯の植物を、きっかけで評価する。
	EvaluateHousehold(ctx context.Context, householdID uuid.UUID, trigger advisor.Trigger)
	// RetractWeatherAdvice は、世帯の天気の助言の未回答のものを撤回する。
	RetractWeatherAdvice(ctx context.Context, householdID uuid.UUID)
}

func NewWeatherUpdater(forecasts ForecastRepository, provider WeatherProvider, advice WeatherAdvice, now func() time.Time, logger *slog.Logger) *WeatherUpdater {
	return &WeatherUpdater{forecasts: forecasts, provider: provider, advice: advice, now: now, logger: logger}
}

// Today は、予報の日付での今日（日本時間）である。
func (u *WeatherUpdater) Today() civil.Date {
	return civil.DateOf(u.now().In(weatherZone))
}

// Update は、地点の予報を1回の呼び出しでまとめて取り（提供元が問い合わせを分ける）、地点ごとに置き換えて保存する。
//   - 取れなかった地点・保存できなかった地点は、前の予報を残して Failed に数える（要件2-4）
//   - 今日・明日の予報が前と変わった地点は、その地点の世帯に天気の変更を知らせる
//
// err は、提供元が続けられない（ctx が終わった）ときだけ返す。
func (u *WeatherUpdater) Update(ctx context.Context, points []domain.GridPoint) (WeatherUpdate, error) {
	var res WeatherUpdate
	if len(points) == 0 {
		return res, nil
	}
	got, failed, err := u.provider.Forecasts(ctx, points, ForecastDays)
	if err != nil {
		return res, fmt.Errorf("fetch forecasts: %w", err)
	}
	res.Failed = len(failed)
	today := u.Today()
	for _, f := range got {
		previous, saved, err := u.forecasts.Replace(ctx, f)
		if err != nil {
			u.logger.ErrorContext(ctx, "save forecast failed", slog.Any("point", f.Point), slog.Any("error", err))
			res.Failed++
			continue
		}
		res.Fetched++
		// 丸めた後の値（saved）で比べる。丸める前の値では、同じ予報でも変わったことになる
		if saved.SameFrom(previous, today, changeDays) {
			continue
		}
		households, err := u.forecasts.NotifyChanged(ctx, f.Point)
		if err != nil {
			// 予報は保存できているので、失敗には数えない（アプリは次に開いたときに新しい予報を読む）
			u.logger.ErrorContext(ctx, "notify weather change failed", slog.Any("point", f.Point), slog.Any("error", err))
			continue
		}
		res.Changed++
		if u.advice != nil {
			// 天気の助言を新しい予報で作り直す。出さなくなった今日の助言は撤回される（weather-advice 要件7-8）
			for _, id := range households {
				u.advice.EvaluateHousehold(ctx, id, advisor.TriggerWeatherUpdated)
			}
		}
	}
	return res, nil
}

// FetchIfMissing は、地点に今日の予報が保存されていなければ、その地点の予報を取って保存する（要件2-2）。
// 同じ地点のほかの世帯のために今日の予報があれば、取りに行かない（問い合わせを増やさない。要件2-5）。
// 呼び出し元（世帯の保存）を失敗にしないよう、エラーは返さずログに残す。取れなければ、次の定期実行で取る。
func (u *WeatherUpdater) FetchIfMissing(ctx context.Context, p domain.GridPoint) {
	stored, ok, err := u.forecasts.Forecast(ctx, p)
	if err != nil {
		u.logger.WarnContext(ctx, "read stored forecast failed; fetching", slog.Any("point", p), slog.Any("error", err))
	} else if ok {
		if _, has := stored.Day(u.Today()); has {
			return
		}
	}
	res, err := u.Update(ctx, []domain.GridPoint{p})
	if err != nil || res.Failed > 0 {
		u.logger.WarnContext(ctx, "fetch forecast for a new place failed; will retry at the next scheduled fetch", slog.Any("point", p), slog.Any("error", err))
	}
}

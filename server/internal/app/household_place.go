package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// HouseholdWeatherRepository は、世帯の地域から引いた位置の保存先である（実装は adapter/postgres）。
type HouseholdWeatherRepository interface {
	// SetWeatherPlace は、地域から位置を引いた結果（天気の状態と位置）を保存し、世帯の変更を知らせる。
	// 天気の状態が pending で、地域が region（引き当てを始めたときの地域）のままの場合だけ書く。
	// 書かなかった（引き当ての間に地域が変わった、すでに引かれていた）ときは ok が false。
	SetWeatherPlace(ctx context.Context, id uuid.UUID, region domain.Region, status domain.WeatherStatus, point *domain.GridPoint) (h domain.Household, ok bool, err error)
	// PendingWeather は、天気の状態が pending の世帯を、古い順に limit 件まで返す。
	PendingWeather(ctx context.Context, limit int) ([]domain.Household, error)
}

// HouseholdPlaces は、世帯の地域から位置を引く（実装は HouseholdPlaceResolver）。
type HouseholdPlaces interface {
	// Resolve は、天気の状態が pending の世帯の位置を引いて保存し、保存したあとの世帯を返す。
	// 引けなかった・保存しなかったときは、h をそのまま返す。エラーは返さない（世帯の保存を失敗にしない）。
	Resolve(ctx context.Context, h domain.Household) domain.Household
}

// PlaceSummary は、引き直しを待っている世帯の位置を引いた結果である。
type PlaceSummary struct {
	Resolved int // 引いた結果（見つかった・見つからない）を保存した世帯の数
	Failed   int // 問い合わせられなかった・保存できなかった世帯の数（pending のまま、次の実行で引き直す）
}

// HouseholdPlaceResolver は、世帯の地域から位置を引き、天気の状態と位置を保存する（weather-advice 要件1）。
// 権限は自分では確かめない。呼び出し元（世帯の作成・変更、天気の取得のジョブ）が確かめる。
type HouseholdPlaceResolver struct {
	households HouseholdWeatherRepository
	provider   WeatherProvider
	forecasts  PointForecasts // nil なら、位置が決まった直後の予報の取得をしない
	advice     WeatherAdvice  // nil なら、天気の助言の評価・撤回をしない
	logger     *slog.Logger
	// Timeout は、提供元への位置の問い合わせを打ち切る時間である（初期値3秒）。世帯の保存の応答を待たせすぎないため。
	Timeout time.Duration
	// FetchTimeout は、位置が決まった直後の予報の取得を打ち切る時間である（初期値5秒）。
	FetchTimeout time.Duration
}

func NewHouseholdPlaceResolver(households HouseholdWeatherRepository, provider WeatherProvider, forecasts PointForecasts, advice WeatherAdvice, logger *slog.Logger) *HouseholdPlaceResolver {
	return &HouseholdPlaceResolver{
		households: households, provider: provider, forecasts: forecasts, advice: advice, logger: logger,
		Timeout: 3 * time.Second, FetchTimeout: 5 * time.Second,
	}
}

// placeOutcome は、1つの世帯の位置を引いた結果である。
type placeOutcome int

const (
	placeSkipped placeOutcome = iota // pending でないので引かなかった
	placeSaved                       // 引いた結果を保存した
	placeFailed                      // 問い合わせられなかった・保存できなかった（pending のまま）
	placeStale                       // 引き当ての間に地域が変わったので、結果を捨てた
)

// Resolve は、天気の状態が pending の世帯の位置を引く。
//   - 見つかった：active にして、0.1度に丸めた位置を保存し、その地点の予報を待ちすぎない時間で取る（要件2-2）
//   - 見つからない：place_not_found にする（地域が変わるまで引き直さない）
//   - 問い合わせられない：保存せず pending のままにする（天気の取得のジョブが引き直す。要件1-10）
//
// 保存は、引き当てを始めたときの地域がいまも同じ場合だけ行う（引き当ての間に地域がまた変わったら、古い結果で上書きしない）。
func (r *HouseholdPlaceResolver) Resolve(ctx context.Context, h domain.Household) domain.Household {
	if h.WeatherPoint == nil && r.advice != nil {
		// 地点がない（地域が変わって消えた・そろわない・見つからない）世帯に、前の地点の天気の助言を残さない（要件1-5）。
		// 地点が決まったままの世帯（名前だけ変えた）では撤回しない
		r.advice.RetractWeatherAdvice(ctx, h.ID)
	}
	saved, outcome := r.resolve(ctx, h)
	if outcome != placeSaved {
		return h
	}
	if r.forecasts != nil && saved.WeatherPoint != nil {
		fetchCtx, cancel := context.WithTimeout(ctx, r.FetchTimeout)
		r.forecasts.FetchIfMissing(fetchCtx, *saved.WeatherPoint)
		cancel()
	}
	r.evaluate(ctx, saved)
	return saved
}

// evaluate は、地点が決まった世帯の植物を、weather_updated で評価する（要件7-8）。
// その地点の予報がすでに保存されていて変わらなければ、予報の更新では評価されないため、ここで評価する。
// 予報を取ったときは予報の更新でも評価されるが、重複防止のキーで提案は増えない。
func (r *HouseholdPlaceResolver) evaluate(ctx context.Context, h domain.Household) {
	if r.advice != nil && h.WeatherPoint != nil {
		r.advice.EvaluateHousehold(ctx, h.ID, advisor.TriggerWeatherUpdated)
	}
}

// ResolvePending は、天気の状態が pending の世帯（前に問い合わせられなかった世帯）の位置を、古い順に limit 件まで引く。
// 天気の取得のジョブが、地点の予報をまとめて取る前に呼ぶので、ここでは予報を取らない。地点が決まった世帯は評価する
// （予報がまだない地点なら、何も出さず、このあとの予報の更新で評価される）。
// 世帯を読めなかった・ctx が終わったときだけ err を返す。
func (r *HouseholdPlaceResolver) ResolvePending(ctx context.Context, limit int) (PlaceSummary, error) {
	var sum PlaceSummary
	households, err := r.households.PendingWeather(ctx, limit)
	if err != nil {
		return sum, fmt.Errorf("list pending households: %w", err)
	}
	for _, h := range households {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		switch saved, outcome := r.resolve(ctx, h); outcome {
		case placeSaved:
			sum.Resolved++
			r.evaluate(ctx, saved)
		case placeFailed:
			sum.Failed++
		}
	}
	return sum, nil
}

// resolve は、1つの世帯の位置を引いて保存する。
func (r *HouseholdPlaceResolver) resolve(ctx context.Context, h domain.Household) (domain.Household, placeOutcome) {
	if h.WeatherStatus != domain.WeatherPending {
		return h, placeSkipped
	}
	log := r.logger.With(slog.String("household_id", h.ID.String()))

	resolveCtx, cancel := context.WithTimeout(ctx, r.Timeout)
	point, found, err := r.provider.ResolvePlace(resolveCtx, h.Region)
	cancel()
	if err != nil {
		// 地域の名前は利用者の入力なので、ログには出さない
		log.WarnContext(ctx, "resolve household place failed; will retry later", slog.String("provider", r.provider.Name()), slog.Any("error", err))
		return h, placeFailed
	}

	status, at := domain.WeatherPlaceNotFound, (*domain.GridPoint)(nil)
	if found {
		status, at = domain.WeatherActive, &point
	}
	saved, ok, err := r.households.SetWeatherPlace(ctx, h.ID, h.Region, status, at)
	if err != nil {
		log.ErrorContext(ctx, "save household place failed", slog.Any("error", err))
		return h, placeFailed
	}
	if !ok {
		log.InfoContext(ctx, "household region changed while resolving; discarded the result")
		return h, placeStale
	}
	return saved, placeSaved
}

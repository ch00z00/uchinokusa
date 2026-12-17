package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// HouseholdWeatherRepository は、世帯の地域から引いた位置の保存先である（実装は adapter/postgres）。
type HouseholdWeatherRepository interface {
	// SetWeatherPlace は、地域から位置を引いた結果（天気の状態と位置）を保存し、世帯の変更を知らせる。
	// 天気の状態が pending で、地域が region（引き当てを始めたときの地域）のままの場合だけ書く。
	// 書かなかった（引き当ての間に地域が変わった、すでに引かれていた）ときは ok が false。
	SetWeatherPlace(ctx context.Context, id uuid.UUID, region domain.Region, status domain.WeatherStatus, point *domain.GridPoint) (h domain.Household, ok bool, err error)
}

// HouseholdPlaces は、世帯の地域から位置を引く（実装は HouseholdPlaceResolver）。
type HouseholdPlaces interface {
	// Resolve は、天気の状態が pending の世帯の位置を引いて保存し、保存したあとの世帯を返す。
	// 引けなかった・保存しなかったときは、h をそのまま返す。エラーは返さない（世帯の保存を失敗にしない）。
	Resolve(ctx context.Context, h domain.Household) domain.Household
}

// HouseholdPlaceResolver は、世帯の地域から位置を引き、天気の状態と位置を保存する（weather-advice 要件1）。
// 権限は自分では確かめない。呼び出し元（世帯の作成・変更、天気の取得のジョブ）が確かめる。
type HouseholdPlaceResolver struct {
	households HouseholdWeatherRepository
	provider   WeatherProvider
	logger     *slog.Logger
	// Timeout は、提供元への問い合わせを打ち切る時間である（初期値3秒）。世帯の保存の応答を待たせすぎないため。
	Timeout time.Duration
}

func NewHouseholdPlaceResolver(households HouseholdWeatherRepository, provider WeatherProvider, logger *slog.Logger) *HouseholdPlaceResolver {
	return &HouseholdPlaceResolver{households: households, provider: provider, logger: logger, Timeout: 3 * time.Second}
}

// Resolve は、天気の状態が pending の世帯の位置を引く。
//   - 見つかった：active にして、0.1度に丸めた位置を保存する
//   - 見つからない：place_not_found にする（地域が変わるまで引き直さない）
//   - 問い合わせられない：保存せず pending のままにする（天気の取得のジョブが引き直す。要件1-10）
//
// 保存は、引き当てを始めたときの地域がいまも同じ場合だけ行う（引き当ての間に地域がまた変わったら、古い結果で上書きしない）。
func (r *HouseholdPlaceResolver) Resolve(ctx context.Context, h domain.Household) domain.Household {
	if h.WeatherStatus != domain.WeatherPending {
		return h
	}
	log := r.logger.With(slog.String("household_id", h.ID.String()))

	resolveCtx, cancel := context.WithTimeout(ctx, r.Timeout)
	point, found, err := r.provider.ResolvePlace(resolveCtx, h.Region)
	cancel()
	if err != nil {
		// 地域の名前は利用者の入力なので、ログには出さない
		log.WarnContext(ctx, "resolve household place failed; will retry later", slog.String("provider", r.provider.Name()), slog.Any("error", err))
		return h
	}

	status, at := domain.WeatherPlaceNotFound, (*domain.GridPoint)(nil)
	if found {
		status, at = domain.WeatherActive, &point
	}
	saved, ok, err := r.households.SetWeatherPlace(ctx, h.ID, h.Region, status, at)
	if err != nil {
		log.ErrorContext(ctx, "save household place failed", slog.Any("error", err))
		return h
	}
	if !ok {
		log.InfoContext(ctx, "household region changed while resolving; discarded the result")
		return h
	}
	return saved
}

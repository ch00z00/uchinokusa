package postgres

import (
	"context"
	"fmt"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/sqlcgen"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// WeatherRepository は、地点ごとの天気予報（weather_forecasts）と、世帯の地点へのアクセスを提供する
// （weather-advice のタスク 2.1）。予報は世帯のデータではないので、保存では変更のイベントを出さない。
// 今日・明日の予報が変わったかは app.WeatherUpdater が決め、NotifyChanged で地点の世帯に知らせる。
type WeatherRepository struct {
	pool *pgxpool.Pool
	q    *sqlcgen.Queries
}

func NewWeatherRepository(pool *pgxpool.Pool) *WeatherRepository {
	return &WeatherRepository{pool: pool, q: sqlcgen.New(pool)}
}

// Points は、地点がある世帯の、重複のない地点の一覧を、緯度・経度の順に返す。
func (r *WeatherRepository) Points(ctx context.Context) ([]domain.GridPoint, error) {
	rows, err := r.q.ListWeatherPoints(ctx)
	if err != nil {
		return nil, fmt.Errorf("list weather points: %w", err)
	}
	out := make([]domain.GridPoint, len(rows))
	for n, row := range rows {
		out[n] = domain.GridPoint{Lat: row.Lat, Lon: row.Lon}
	}
	return out, nil
}

// HouseholdsAt は、その地点にある世帯の ID を返す（予報が変わった地点の世帯を評価するため）。
func (r *WeatherRepository) HouseholdsAt(ctx context.Context, p domain.GridPoint) ([]uuid.UUID, error) {
	ids, err := r.q.ListHouseholdIDsAtPoint(ctx, sqlcgen.ListHouseholdIDsAtPointParams{Lat: p.Lat, Lon: p.Lon})
	if err != nil {
		return nil, fmt.Errorf("list households at point: %w", err)
	}
	return ids, nil
}

// Forecast は、地点の予報を返す。なければ false を返す。
func (r *WeatherRepository) Forecast(ctx context.Context, p domain.GridPoint) (domain.Forecast, bool, error) {
	rows, err := r.q.ListForecastDays(ctx, sqlcgen.ListForecastDaysParams{Lat: p.Lat, Lon: p.Lon})
	if err != nil {
		return domain.Forecast{}, false, fmt.Errorf("list forecast days: %w", err)
	}
	if len(rows) == 0 {
		return domain.Forecast{}, false, nil
	}
	return toDomainForecast(p, rows), true, nil
}

// Replace は、地点の予報を丸ごと置き換え、置き換える前の予報（なければゼロ値）と、保存した予報を返す。
// 保存した予報は、DB で丸めた後の値である。助言を作り直すかは、previous と saved を比べて決める
// （丸める前の値と比べると、同じ予報でも違うと判定してしまうため）。
func (r *WeatherRepository) Replace(ctx context.Context, f domain.Forecast) (previous, saved domain.Forecast, err error) {
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		old, err := q.ListForecastDaysForUpdate(ctx, sqlcgen.ListForecastDaysForUpdateParams{Lat: f.Point.Lat, Lon: f.Point.Lon})
		if err != nil {
			return fmt.Errorf("read previous forecast: %w", err)
		}
		if len(old) > 0 {
			previous = toDomainForecast(f.Point, old)
		}
		if err := q.DeleteForecastDays(ctx, sqlcgen.DeleteForecastDaysParams{Lat: f.Point.Lat, Lon: f.Point.Lon}); err != nil {
			return fmt.Errorf("delete forecast days: %w", err)
		}
		rows := make([]sqlcgen.WeatherForecast, 0, len(f.Days))
		for _, d := range f.Days {
			row, err := q.InsertForecastDay(ctx, sqlcgen.InsertForecastDayParams{
				GridLat:           f.Point.Lat,
				GridLon:           f.Point.Lon,
				ForecastDate:      pgDate(d.Date),
				Provider:          f.Provider,
				FetchedAt:         f.FetchedAt,
				WeatherCode:       int16Ptr(d.WeatherCode),
				TempMaxC:          d.TempMaxC,
				TempMinC:          d.TempMinC,
				PrecipitationMm:   d.PrecipitationMM,
				PrecipProbability: int16Ptr(d.PrecipProbabilityPc),
				HumidityMean:      int16Ptr(d.HumidityMeanPc),
				HumidityMin:       int16Ptr(d.HumidityMinPc),
				UvIndexMax:        d.UVIndexMax,
				ShortwaveSumMj:    d.ShortwaveSumMJ,
				SunshineHours:     d.SunshineHours,
				WindMaxMs:         d.WindMaxMS,
				GustMaxMs:         d.GustMaxMS,
			})
			if err != nil {
				return fmt.Errorf("insert forecast day %s: %w", d.Date, err)
			}
			rows = append(rows, row)
		}
		saved = toDomainForecast(f.Point, rows)
		return nil
	})
	if err != nil {
		return domain.Forecast{}, domain.Forecast{}, err
	}
	return previous, saved, nil
}

// Prune は、before より前の日の予報と、どの世帯も使っていない地点の予報を消し、消した行の数を返す。
func (r *WeatherRepository) Prune(ctx context.Context, before civil.Date) (int64, error) {
	n, err := r.q.PruneForecasts(ctx, pgDate(before))
	if err != nil {
		return 0, fmt.Errorf("prune forecasts: %w", err)
	}
	return n, nil
}

// toDomainForecast は、地点の行（日付の順）を予報にする。提供元と取得した日時は、地点の行で同じなので、最初の行から取る。
func toDomainForecast(p domain.GridPoint, rows []sqlcgen.WeatherForecast) domain.Forecast {
	f := domain.Forecast{Point: p, Days: make([]domain.WeatherDay, len(rows))}
	if len(rows) > 0 {
		f.Provider, f.FetchedAt = rows[0].Provider, rows[0].FetchedAt
	}
	for n, row := range rows {
		f.Days[n] = domain.WeatherDay{
			Date:                civilDate(row.ForecastDate),
			WeatherCode:         intPtr(row.WeatherCode),
			TempMaxC:            row.TempMaxC,
			TempMinC:            row.TempMinC,
			PrecipitationMM:     row.PrecipitationMm,
			PrecipProbabilityPc: intPtr(row.PrecipProbability),
			HumidityMeanPc:      intPtr(row.HumidityMean),
			HumidityMinPc:       intPtr(row.HumidityMin),
			UVIndexMax:          row.UvIndexMax,
			ShortwaveSumMJ:      row.ShortwaveSumMj,
			SunshineHours:       row.SunshineHours,
			WindMaxMS:           row.WindMaxMs,
			GustMaxMS:           row.GustMaxMs,
		}
	}
	return f
}

func int16Ptr(v *int) *int16 {
	if v == nil {
		return nil
	}
	n := int16(*v) // 天気コード（0〜99）・百分率（0〜100）なので、int16 に収まる
	return &n
}

func intPtr(v *int16) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// NotifyChanged は、地点にある世帯に、天気の変更（今日・明日の予報が変わった）を知らせ、その世帯の ID を返す。
// アプリは、今日やること一覧（今日の天気）を取り直す。
func (r *WeatherRepository) NotifyChanged(ctx context.Context, p domain.GridPoint) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		var err error
		ids, err = q.ListHouseholdIDsAtPoint(ctx, sqlcgen.ListHouseholdIDsAtPointParams{Lat: p.Lat, Lon: p.Lon})
		if err != nil {
			return fmt.Errorf("list households at point: %w", err)
		}
		for _, id := range ids {
			ch.add(id, domain.ChangeWeather, id, domain.ChangeUpdated, uuid.Nil)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

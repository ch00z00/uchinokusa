package openmeteo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// maxPointsPerRequest は、1回の問い合わせにまとめる地点の数の上限である。
// URL の長さを抑え、1つの問い合わせの失敗で失う地点を限るため。
const maxPointsPerRequest = 50

// dailyVariables は、問い合わせる日ごとの項目である（2026-12-17 に実際の応答で項目名を確かめた）。
var dailyVariables = []string{
	"weather_code",
	"temperature_2m_max",
	"temperature_2m_min",
	"precipitation_sum",
	"precipitation_probability_max",
	"relative_humidity_2m_mean",
	"relative_humidity_2m_min",
	"uv_index_max",
	"shortwave_radiation_sum",
	"sunshine_duration",
	"wind_speed_10m_max",
	"wind_gusts_10m_max",
}

// forecastItem は、1地点分の応答である。
// 複数の地点をまとめると、地点ごとのこの形の配列が返り、2つめ以降に location_id（問い合わせた順の番号）がつく。
// 1地点だけのときは、配列ではなくこの形がそのまま返る。
// 応答の latitude・longitude は、提供元の格子に寄せた座標で、問い合わせた座標と一致しないので使わない。
type forecastItem struct {
	LocationID int `json:"location_id"`
	Daily      struct {
		Time                        []string   `json:"time"`
		WeatherCode                 []*float64 `json:"weather_code"`
		Temperature2mMax            []*float64 `json:"temperature_2m_max"`
		Temperature2mMin            []*float64 `json:"temperature_2m_min"`
		PrecipitationSum            []*float64 `json:"precipitation_sum"`
		PrecipitationProbabilityMax []*float64 `json:"precipitation_probability_max"`
		RelativeHumidity2mMean      []*float64 `json:"relative_humidity_2m_mean"`
		RelativeHumidity2mMin       []*float64 `json:"relative_humidity_2m_min"`
		UVIndexMax                  []*float64 `json:"uv_index_max"`
		ShortwaveRadiationSum       []*float64 `json:"shortwave_radiation_sum"`
		SunshineDuration            []*float64 `json:"sunshine_duration"` // 秒
		WindSpeed10mMax             []*float64 `json:"wind_speed_10m_max"`
		WindGusts10mMax             []*float64 `json:"wind_gusts_10m_max"`
	} `json:"daily"`
}

// Forecasts は、地点ごとの、今日から days 日分の日ごとの予報を返す。
// 地点を maxPointsPerRequest ずつまとめて問い合わせ、失敗した問い合わせの地点と、形の崩れた地点を failed に入れる。
// ctx が終わったときだけ、残りを問い合わせずに err を返す。
func (c *Client) Forecasts(ctx context.Context, points []domain.GridPoint, days int) (got []domain.Forecast, failed []domain.GridPoint, err error) {
	if days < 1 || days > 16 {
		return nil, nil, fmt.Errorf("openmeteo: days must be between 1 and 16, got %d", days)
	}
	for start := 0; start < len(points); start += maxPointsPerRequest {
		batch := points[start:min(start+maxPointsPerRequest, len(points))]
		items, err := c.fetchForecasts(ctx, batch, days)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return got, failed, ctxErr
			}
			failed = append(failed, batch...)
			continue
		}
		fetchedAt := c.now()
		for i, p := range batch {
			f, err := toForecast(items[i], p)
			if err != nil {
				failed = append(failed, p)
				continue
			}
			f.FetchedAt = fetchedAt
			got = append(got, f)
		}
	}
	return got, failed, nil
}

// fetchForecasts は、1回の問い合わせで、batch の地点の応答を、batch と同じ順に並べて返す。
func (c *Client) fetchForecasts(ctx context.Context, batch []domain.GridPoint, days int) ([]forecastItem, error) {
	lats := make([]string, len(batch))
	lons := make([]string, len(batch))
	for i, p := range batch {
		lats[i] = strconv.FormatFloat(p.Lat, 'f', -1, 64)
		lons[i] = strconv.FormatFloat(p.Lon, 'f', -1, 64)
	}
	body, err := c.get(ctx, c.ForecastURL, url.Values{
		"latitude":        {strings.Join(lats, ",")},
		"longitude":       {strings.Join(lons, ",")},
		"daily":           {strings.Join(dailyVariables, ",")},
		"timezone":        {c.TimeZone},
		"forecast_days":   {strconv.Itoa(days)},
		"wind_speed_unit": {"ms"},
	})
	if err != nil {
		return nil, err
	}

	var items []forecastItem
	if trimmed := bytes.TrimSpace(body); len(trimmed) > 0 && trimmed[0] == '{' {
		var one forecastItem
		if err := decode(body, &one); err != nil {
			return nil, err
		}
		items = []forecastItem{one}
	} else if err := decode(body, &items); err != nil {
		return nil, err
	}

	// location_id で、問い合わせた順に並べ直す。数が合わない・番号が重なるときは、取り違えを防ぐため、まとめて失敗にする
	if len(items) != len(batch) {
		return nil, fmt.Errorf("openmeteo: got %d locations, want %d", len(items), len(batch))
	}
	ordered := make([]forecastItem, len(batch))
	seen := make([]bool, len(batch))
	for _, it := range items {
		if it.LocationID < 0 || it.LocationID >= len(batch) || seen[it.LocationID] {
			return nil, fmt.Errorf("openmeteo: unexpected location_id %d", it.LocationID)
		}
		seen[it.LocationID] = true
		ordered[it.LocationID] = it
	}
	return ordered, nil
}

// toForecast は、1地点分の応答を、提供元によらない形にする。
// 返されない項目と null の値は nil にする。日付の数と項目の値の数が合わなければ、エラーにする。
func toForecast(it forecastItem, p domain.GridPoint) (domain.Forecast, error) {
	d := it.Daily
	n := len(d.Time)
	if n == 0 {
		return domain.Forecast{}, errors.New("openmeteo: no days")
	}
	for _, values := range [][]*float64{
		d.WeatherCode, d.Temperature2mMax, d.Temperature2mMin, d.PrecipitationSum, d.PrecipitationProbabilityMax,
		d.RelativeHumidity2mMean, d.RelativeHumidity2mMin, d.UVIndexMax, d.ShortwaveRadiationSum, d.SunshineDuration,
		d.WindSpeed10mMax, d.WindGusts10mMax,
	} {
		if values != nil && len(values) != n {
			return domain.Forecast{}, fmt.Errorf("openmeteo: got %d values for %d days", len(values), n)
		}
	}

	f := domain.Forecast{Point: p, Provider: ProviderName, Days: make([]domain.WeatherDay, n)}
	for i, s := range d.Time {
		date, err := civil.ParseDate(s)
		if err != nil {
			return domain.Forecast{}, fmt.Errorf("openmeteo: parse date: %w", err)
		}
		f.Days[i] = domain.WeatherDay{
			Date:                date,
			WeatherCode:         integer(at(d.WeatherCode, i)),
			TempMaxC:            at(d.Temperature2mMax, i),
			TempMinC:            at(d.Temperature2mMin, i),
			PrecipitationMM:     at(d.PrecipitationSum, i),
			PrecipProbabilityPc: percent(at(d.PrecipitationProbabilityMax, i)),
			HumidityMeanPc:      percent(at(d.RelativeHumidity2mMean, i)),
			HumidityMinPc:       percent(at(d.RelativeHumidity2mMin, i)),
			UVIndexMax:          at(d.UVIndexMax, i),
			ShortwaveSumMJ:      at(d.ShortwaveRadiationSum, i),
			SunshineHours:       hours(at(d.SunshineDuration, i)),
			WindMaxMS:           at(d.WindSpeed10mMax, i),
			GustMaxMS:           at(d.WindGusts10mMax, i),
		}
	}
	return f, nil
}

// at は、項目が返されなかったときに nil を返す。
func at(values []*float64, i int) *float64 {
	if values == nil {
		return nil
	}
	return values[i]
}

func integer(v *float64) *int {
	if v == nil {
		return nil
	}
	n := int(math.Round(*v))
	return &n
}

// percent は、百分率を整数に丸める。0〜100 の外の値は、使わない（nil にする）。
func percent(v *float64) *int {
	if v == nil || *v < 0 || *v > 100 {
		return nil
	}
	return integer(v)
}

// hours は、秒を時間に直す。
func hours(seconds *float64) *float64 {
	if seconds == nil {
		return nil
	}
	h := *seconds / 3600
	return &h
}

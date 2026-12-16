package domain

import (
	"time"

	"cloud.google.com/go/civil"
)

// 天気予報（weather-advice 要件2、設計の「WeatherDay と Forecast」）。
// 予報は、提供元によらない形で持つ。提供元の名前は記録するだけにする（要件2-6・2-8）。

// WeatherDay は、1日分の予報である。提供元が返さない項目は nil にし、その項目を使う助言は出さない。
type WeatherDay struct {
	Date                civil.Date
	WeatherCode         *int     // WMO の天気コード
	TempMaxC            *float64 // 最高気温（℃）
	TempMinC            *float64 // 最低気温（℃）
	PrecipitationMM     *float64 // 日の降水量（mm）
	PrecipProbabilityPc *int     // 日の最大の降水確率（%）
	HumidityMeanPc      *int     // 日の平均の相対湿度（%）
	HumidityMinPc       *int     // 日の最小の相対湿度（%）
	UVIndexMax          *float64 // 日の最大の UV 指数
	ShortwaveSumMJ      *float64 // 日の日射量（MJ/m²）
	SunshineHours       *float64 // 日照時間（時間）
	WindMaxMS           *float64 // 日の最大の風速（m/s）
	GustMaxMS           *float64 // 日の最大の瞬間風速（m/s）
}

// Equal は、すべての項目の値が同じかを返す。ポインターは、指す値で比べる（nil どうしは同じ）。
func (d WeatherDay) Equal(o WeatherDay) bool {
	return d.Date == o.Date &&
		samePtr(d.WeatherCode, o.WeatherCode) &&
		samePtr(d.TempMaxC, o.TempMaxC) &&
		samePtr(d.TempMinC, o.TempMinC) &&
		samePtr(d.PrecipitationMM, o.PrecipitationMM) &&
		samePtr(d.PrecipProbabilityPc, o.PrecipProbabilityPc) &&
		samePtr(d.HumidityMeanPc, o.HumidityMeanPc) &&
		samePtr(d.HumidityMinPc, o.HumidityMinPc) &&
		samePtr(d.UVIndexMax, o.UVIndexMax) &&
		samePtr(d.ShortwaveSumMJ, o.ShortwaveSumMJ) &&
		samePtr(d.SunshineHours, o.SunshineHours) &&
		samePtr(d.WindMaxMS, o.WindMaxMS) &&
		samePtr(d.GustMaxMS, o.GustMaxMS)
}

func samePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// Forecast は、地点の日ごとの予報である。
type Forecast struct {
	Point     GridPoint
	Provider  string    // 例："open-meteo"
	FetchedAt time.Time // 取得した日時
	Days      []WeatherDay
}

// Day は、その日の予報を返す。なければ false を返す。
func (f Forecast) Day(d civil.Date) (WeatherDay, bool) {
	for _, w := range f.Days {
		if w.Date == d {
			return w, true
		}
	}
	return WeatherDay{}, false
}

// SameFrom は、from から days 日分（今日・明日など）の予報が、other と同じかを返す。
// 天気の助言を作り直すかの判定に使う（同じなら作り直さない）。取得した日時と提供元は比べない。
// どちらかにその日の予報がなければ、同じとはみなさない（作り直す側に倒す）。
func (f Forecast) SameFrom(other Forecast, from civil.Date, days int) bool {
	for i := range days {
		d := from.AddDays(i)
		a, ok := f.Day(d)
		if !ok {
			return false
		}
		b, ok := other.Day(d)
		if !ok || !a.Equal(b) {
			return false
		}
	}
	return true
}

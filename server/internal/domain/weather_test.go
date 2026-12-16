package domain_test

import (
	"testing"
	"time"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

var (
	dec16 = civil.Date{Year: 2026, Month: 12, Day: 16}
	dec17 = dec16.AddDays(1)
	dec18 = dec16.AddDays(2)
)

func wday(d civil.Date, tempMin float64, precipProb int) domain.WeatherDay {
	return domain.WeatherDay{Date: d, TempMinC: ptr(tempMin), PrecipProbabilityPc: ptr(precipProb)}
}

func forecast(days ...domain.WeatherDay) domain.Forecast {
	return domain.Forecast{
		Point:     domain.GridPoint{Lat: 35.6, Lon: 139.6},
		Provider:  "open-meteo",
		FetchedAt: time.Date(2026, 12, 16, 4, 30, 0, 0, time.UTC),
		Days:      days,
	}
}

func TestForecastDay(t *testing.T) {
	t.Parallel()

	f := forecast(wday(dec16, 3, 10), wday(dec17, 5, 80))
	got, ok := f.Day(dec17)
	if !ok || got.Date != dec17 || *got.TempMinC != 5 {
		t.Errorf("Day(dec17) = %+v, %v", got, ok)
	}
	if _, ok := f.Day(dec18); ok {
		t.Error("Day(dec18): want false")
	}
}

func TestForecastSameFrom(t *testing.T) {
	t.Parallel()

	base := forecast(wday(dec16, 3, 10), wday(dec17, 5, 80), wday(dec18, 7, 0))
	later := base
	later.FetchedAt = base.FetchedAt.Add(6 * time.Hour)
	later.Provider = "fake" // 取得した日時と提供元は、比べない

	tests := []struct {
		name  string
		other domain.Forecast
		want  bool
	}{
		{"同じ予報（取得した日時と提供元だけ違う）", later, true},
		{"明後日だけ変わったなら、今日・明日は同じ", forecast(wday(dec16, 3, 10), wday(dec17, 5, 80), wday(dec18, 9, 50)), true},
		{"明日の降水確率が変わった", forecast(wday(dec16, 3, 10), wday(dec17, 5, 60), wday(dec18, 7, 0)), false},
		{"今日の項目がなくなった（nil になった）", forecast(domain.WeatherDay{Date: dec16, PrecipProbabilityPc: ptr(10)}, wday(dec17, 5, 80)), false},
		{"明日の予報がない", forecast(wday(dec16, 3, 10)), false},
		{"前の予報がない（ゼロ値）", domain.Forecast{}, false},
		{"日がずれた予報（昨日からの予報）も、今日・明日で比べる", forecast(wday(dec16.AddDays(-1), 0, 0), wday(dec16, 3, 10), wday(dec17, 5, 80)), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := base.SameFrom(tt.other, dec16, 2); got != tt.want {
				t.Errorf("SameFrom = %v, want %v", got, tt.want)
			}
			if got := tt.other.SameFrom(base, dec16, 2); got != tt.want {
				t.Errorf("SameFrom (reversed) = %v, want %v", got, tt.want)
			}
		})
	}
}

// すべての項目を比べる（項目を足したときに、比べ忘れないように）
func TestWeatherDayEqualComparesEveryField(t *testing.T) {
	t.Parallel()

	full := domain.WeatherDay{
		Date: dec16, WeatherCode: ptr(61), TempMaxC: ptr(10.0), TempMinC: ptr(3.0), PrecipitationMM: ptr(5.0),
		PrecipProbabilityPc: ptr(80), HumidityMeanPc: ptr(70), HumidityMinPc: ptr(50), UVIndexMax: ptr(2.5),
		ShortwaveSumMJ: ptr(8.1), SunshineHours: ptr(3.2), WindMaxMS: ptr(4.0), GustMaxMS: ptr(9.0),
	}
	changes := map[string]func(*domain.WeatherDay){
		"Date":                func(d *domain.WeatherDay) { d.Date = dec17 },
		"WeatherCode":         func(d *domain.WeatherDay) { d.WeatherCode = ptr(0) },
		"TempMaxC":            func(d *domain.WeatherDay) { d.TempMaxC = ptr(11.0) },
		"TempMinC":            func(d *domain.WeatherDay) { d.TempMinC = nil },
		"PrecipitationMM":     func(d *domain.WeatherDay) { d.PrecipitationMM = ptr(0.0) },
		"PrecipProbabilityPc": func(d *domain.WeatherDay) { d.PrecipProbabilityPc = ptr(20) },
		"HumidityMeanPc":      func(d *domain.WeatherDay) { d.HumidityMeanPc = ptr(71) },
		"HumidityMinPc":       func(d *domain.WeatherDay) { d.HumidityMinPc = nil },
		"UVIndexMax":          func(d *domain.WeatherDay) { d.UVIndexMax = ptr(2.6) },
		"ShortwaveSumMJ":      func(d *domain.WeatherDay) { d.ShortwaveSumMJ = ptr(8.2) },
		"SunshineHours":       func(d *domain.WeatherDay) { d.SunshineHours = ptr(3.3) },
		"WindMaxMS":           func(d *domain.WeatherDay) { d.WindMaxMS = ptr(4.1) },
		"GustMaxMS":           func(d *domain.WeatherDay) { d.GustMaxMS = ptr(9.1) },
	}
	same := full
	same.TempMaxC = ptr(10.0) // 別のポインターでも、値が同じなら同じ
	if !full.Equal(same) {
		t.Error("same values with different pointers: want equal")
	}
	for field, change := range changes {
		other := full
		change(&other)
		if full.Equal(other) {
			t.Errorf("%s changed: want not equal", field)
		}
	}
}

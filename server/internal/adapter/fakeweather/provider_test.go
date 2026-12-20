package fakeweather_test

import (
	"testing"
	"time"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/fakeweather"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

var _ app.WeatherProvider = (*fakeweather.Provider)(nil)

// 2026-12-16 23:30 UTC は、日本時間の 12-17 8:30
var now = time.Date(2026, 12, 16, 23, 30, 0, 0, time.UTC)

func TestResolvePlace(t *testing.T) {
	t.Parallel()
	p := fakeweather.New(func() time.Time { return now })
	tests := []struct {
		region    domain.Region
		wantFound bool
		wantErr   bool
	}{
		{domain.Region{Prefecture: "東京都", City: "世田谷区"}, true, false},
		{domain.Region{Prefecture: "北海道", City: "札幌市"}, true, false},
		{domain.Region{Prefecture: "東京都", City: fakeweather.NotFoundCity}, false, false},
		{domain.Region{Prefecture: "東京都", City: fakeweather.UnavailableCity}, false, true},
		{domain.Region{Prefecture: "東京都"}, false, false},
	}
	for _, tt := range tests {
		got, found, err := p.ResolvePlace(t.Context(), tt.region)
		if found != tt.wantFound || (err != nil) != tt.wantErr {
			t.Errorf("ResolvePlace(%v) = %v, %v, %v", tt.region, got, found, err)
		}
		if found && got != fakeweather.Point {
			t.Errorf("ResolvePlace(%v) = %v, want %v", tt.region, got, fakeweather.Point)
		}
	}
	// あつい市は、暑い日の予報になる別の地点にする
	if got, found, err := p.ResolvePlace(t.Context(), domain.Region{Prefecture: "沖縄県", City: fakeweather.HotCity}); !found || err != nil || got != fakeweather.HotPoint {
		t.Errorf("ResolvePlace(HotCity) = %v, %v, %v, want %v", got, found, err, fakeweather.HotPoint)
	}
	if fakeweather.HotPoint == fakeweather.Point {
		t.Error("HotPoint must differ from Point")
	}
	// あつい市の位置も、地点の丸め（0.1度）を通る
	if p, err := domain.NewGridPoint(fakeweather.HotPoint.Lat, fakeweather.HotPoint.Lon); err != nil || p != fakeweather.HotPoint {
		t.Errorf("NewGridPoint(HotPoint) = %v, %v", p, err)
	}
}

func TestForecasts(t *testing.T) {
	t.Parallel()
	p := fakeweather.New(func() time.Time { return now })
	a, _ := domain.NewGridPoint(35.7, 139.7)
	b, _ := domain.NewGridPoint(43.1, 141.4)
	got, failed, err := p.Forecasts(t.Context(), []domain.GridPoint{a, b}, 3)
	if err != nil || len(failed) != 0 || len(got) != 2 {
		t.Fatalf("Forecasts() = %v, %v, %v", got, failed, err)
	}
	for i, f := range got {
		if f.Point != []domain.GridPoint{a, b}[i] || f.Provider != "fake" || !f.FetchedAt.Equal(now) || len(f.Days) != 3 {
			t.Errorf("forecast = %+v", f)
		}
		// 日付は日本時間の今日から
		if f.Days[0].Date != (civil.Date{Year: 2026, Month: 12, Day: 17}) || f.Days[2].Date != (civil.Date{Year: 2026, Month: 12, Day: 19}) {
			t.Errorf("dates = %v .. %v", f.Days[0].Date, f.Days[2].Date)
		}
		d := f.Days[0]
		if d.WeatherCode == nil || d.TempMaxC == nil || d.HumidityMeanPc == nil || d.SunshineHours == nil || d.GustMaxMS == nil {
			t.Errorf("day = %+v, want all values", d)
		}
	}
	// ふつうの地点は穏やかな晴れで、暑さの助言は出ない
	if maxC := *got[0].Days[0].TempMaxC; maxC >= 35 {
		t.Errorf("Point: tempMax = %v, want a mild day", maxC)
	}
	// あつい市の地点だけ、毎日、最高気温が HotMaxC になる
	hot, _, _ := p.Forecasts(t.Context(), []domain.GridPoint{a, fakeweather.HotPoint}, 3)
	if *hot[0].Days[0].TempMaxC == fakeweather.HotMaxC {
		t.Errorf("Point: tempMax = %v, want not hot", *hot[0].Days[0].TempMaxC)
	}
	for _, d := range hot[1].Days {
		if d.TempMaxC == nil || *d.TempMaxC != fakeweather.HotMaxC || d.TempMinC == nil || *d.TempMinC >= *d.TempMaxC {
			t.Errorf("HotPoint: day = %+v, want tempMax %v", d, fakeweather.HotMaxC)
		}
	}
	// 同じ時刻なら、いつも同じ予報を返す（予報が変わったと判定されない）
	again, _, _ := p.Forecasts(t.Context(), []domain.GridPoint{a}, 3)
	if !again[0].SameFrom(got[0], got[0].Days[0].Date, 3) {
		t.Error("Forecasts() is not deterministic")
	}
}

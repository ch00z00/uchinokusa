package openmeteo_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/openmeteo"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

var _ app.WeatherProvider = (*openmeteo.Client)(nil)

var fixedNow = time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)

func point(t *testing.T, lat, lon float64) domain.GridPoint {
	t.Helper()
	p, err := domain.NewGridPoint(lat, lon)
	if err != nil {
		t.Fatalf("NewGridPoint(%v, %v): %v", lat, lon, err)
	}
	return p
}

// newClient は、テストのサーバーに向けたクライアントを返す。
func newClient(srv *httptest.Server, timeout time.Duration) *openmeteo.Client {
	c := openmeteo.New(&http.Client{Timeout: timeout}, func() time.Time { return fixedNow })
	c.ForecastURL = srv.URL + "/v1/forecast"
	c.GeocodingURL = srv.URL + "/v1/search"
	return c
}

func TestForecastsTwoPoints(t *testing.T) {
	t.Parallel()
	body, err := os.ReadFile("testdata/forecast_two_points.json")
	if err != nil {
		t.Fatal(err)
	}
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.Write(body)
	}))
	defer srv.Close()

	tokyo, sapporo := point(t, 35.6, 139.7), point(t, 43.1, 141.4)
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), []domain.GridPoint{tokyo, sapporo}, 3)
	if err != nil || len(failed) != 0 {
		t.Fatalf("Forecasts() failed = %v, err = %v", failed, err)
	}

	// 問い合わせ：地点はカンマ区切りでまとめ、風は m/s、日付は世帯のタイムゾーンで区切る
	q := got.URL.Query()
	wantQuery := map[string]string{
		"latitude":        "35.6,43.1",
		"longitude":       "139.7,141.4",
		"timezone":        "Asia/Tokyo",
		"forecast_days":   "3",
		"wind_speed_unit": "ms",
		"daily": "weather_code,temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max," +
			"relative_humidity_2m_mean,relative_humidity_2m_min,uv_index_max,shortwave_radiation_sum,sunshine_duration," +
			"wind_speed_10m_max,wind_gusts_10m_max",
	}
	for k, want := range wantQuery {
		if q.Get(k) != want {
			t.Errorf("query %s = %q, want %q", k, q.Get(k), want)
		}
	}
	if got.URL.Path != "/v1/forecast" {
		t.Errorf("path = %q", got.URL.Path)
	}

	if len(forecasts) != 2 {
		t.Fatalf("len(forecasts) = %d, want 2", len(forecasts))
	}
	// 応答の座標（35.6, 139.6875 など）ではなく、問い合わせた地点に結びつける
	if forecasts[0].Point != tokyo || forecasts[1].Point != sapporo {
		t.Errorf("points = %v, %v", forecasts[0].Point, forecasts[1].Point)
	}
	for _, f := range forecasts {
		if f.Provider != "open-meteo" || !f.FetchedAt.Equal(fixedNow) || len(f.Days) != 3 {
			t.Errorf("forecast = %+v", f)
		}
	}

	// 東京の今日：雨（63）、日照0秒
	d := forecasts[0].Days[0]
	if d.Date != (civil.Date{Year: 2026, Month: 12, Day: 17}) {
		t.Errorf("date = %v", d.Date)
	}
	assertInt(t, "weatherCode", d.WeatherCode, 63)
	assertFloat(t, "tempMax", d.TempMaxC, 6.6)
	assertFloat(t, "tempMin", d.TempMinC, 4.8)
	assertFloat(t, "precip", d.PrecipitationMM, 12.7)
	assertInt(t, "precipProb", d.PrecipProbabilityPc, 100)
	assertInt(t, "humidityMean", d.HumidityMeanPc, 89)
	assertInt(t, "humidityMin", d.HumidityMinPc, 75)
	assertFloat(t, "uv", d.UVIndexMax, 0.5)
	assertFloat(t, "shortwave", d.ShortwaveSumMJ, 1.66)
	assertFloat(t, "sunshine", d.SunshineHours, 0)
	assertFloat(t, "wind", d.WindMaxMS, 2.01)
	assertFloat(t, "gust", d.GustMaxMS, 7.8)

	// 札幌の明日：日照は秒から時間に直す（9579.34秒）
	d = forecasts[1].Days[1]
	if d.Date != (civil.Date{Year: 2026, Month: 12, Day: 18}) {
		t.Errorf("date = %v", d.Date)
	}
	assertFloat(t, "sunshine", d.SunshineHours, 9579.34/3600)
	assertFloat(t, "tempMin", d.TempMinC, -3.3)
	assertFloat(t, "wind", d.WindMaxMS, 8.25)
}

// 1地点だけのときは、配列ではなくオブジェクトが返る。
func TestForecastsSinglePoint(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"latitude":35.6,"longitude":139.6875,"daily":{"time":["2026-12-17"],"weather_code":[3]}}`)
	}))
	defer srv.Close()

	tokyo := point(t, 35.6, 139.7)
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), []domain.GridPoint{tokyo}, 1)
	if err != nil || len(failed) != 0 || len(forecasts) != 1 {
		t.Fatalf("Forecasts() = %v, %v, %v", forecasts, failed, err)
	}
	assertInt(t, "weatherCode", forecasts[0].Days[0].WeatherCode, 3)
}

// 返されない項目と null の値は nil にする（助言の規則はその項目を使わない）。
func TestForecastsMissingAndNullValues(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"daily":{"time":["2026-12-17","2026-12-18"],"temperature_2m_max":[null,8.5],
			"relative_humidity_2m_mean":[70.6,null],"sunshine_duration":[null,3600]}}`)
	}))
	defer srv.Close()

	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), []domain.GridPoint{point(t, 35.6, 139.7)}, 2)
	if err != nil || len(failed) != 0 {
		t.Fatalf("Forecasts() failed = %v, err = %v", failed, err)
	}
	d0, d1 := forecasts[0].Days[0], forecasts[0].Days[1]
	if d0.TempMaxC != nil || d0.SunshineHours != nil || d1.HumidityMeanPc != nil {
		t.Errorf("null values = %v, %v, %v, want nil", d0.TempMaxC, d0.SunshineHours, d1.HumidityMeanPc)
	}
	if d0.WeatherCode != nil || d0.UVIndexMax != nil || d0.GustMaxMS != nil {
		t.Errorf("missing fields should be nil: %+v", d0)
	}
	assertFloat(t, "tempMax", d1.TempMaxC, 8.5)
	assertInt(t, "humidityMean", d0.HumidityMeanPc, 71) // 百分率は整数に丸める
	assertFloat(t, "sunshine", d1.SunshineHours, 1)
}

// 形の崩れた地点だけを失敗にし、ほかの地点の予報は返す。
func TestForecastsMalformedPointFails(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[
			{"daily":{"time":["2026-12-17"],"weather_code":[3]}},
			{"location_id":1,"daily":{"time":["2026-12-17"],"weather_code":[3,3]}},
			{"location_id":2,"daily":{"time":["12/17"],"weather_code":[3]}}
		]`)
	}))
	defer srv.Close()

	a, b, c := point(t, 35.6, 139.7), point(t, 43.1, 141.4), point(t, 34.7, 135.5)
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), []domain.GridPoint{a, b, c}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(forecasts) != 1 || forecasts[0].Point != a {
		t.Errorf("forecasts = %+v, want only %v", forecasts, a)
	}
	if len(failed) != 2 || failed[0] != b || failed[1] != c {
		t.Errorf("failed = %v, want [%v %v]", failed, b, c)
	}
}

// 応答の地点の数が合わなければ、その問い合わせの地点をすべて失敗にする（取り違えを防ぐ）。
func TestForecastsCountMismatchFailsBatch(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"daily":{"time":["2026-12-17"]}}]`)
	}))
	defer srv.Close()

	pts := []domain.GridPoint{point(t, 35.6, 139.7), point(t, 43.1, 141.4)}
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), pts, 1)
	if err != nil || len(forecasts) != 0 || len(failed) != 2 {
		t.Errorf("Forecasts() = %v, %v, %v", forecasts, failed, err)
	}
}

func TestForecastsHTTPFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"429（利用回数の上限）", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":true,"reason":"Minutely API request limit exceeded"}`)
		}},
		{"500", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }},
		{"400（問い合わせの誤り）", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":true,"reason":"Invalid value"}`)
		}},
		{"JSON でない", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `<html>`) }},
		{"タイムアウト", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			pts := []domain.GridPoint{point(t, 35.6, 139.7), point(t, 43.1, 141.4)}
			forecasts, failed, err := newClient(srv, 100*time.Millisecond).Forecasts(t.Context(), pts, 3)
			if err != nil {
				t.Fatalf("err = %v, want nil (failures go to failed)", err)
			}
			if len(forecasts) != 0 || len(failed) != 2 {
				t.Errorf("forecasts = %v, failed = %v", forecasts, failed)
			}
		})
	}
}

// 地点は50ずつまとめて問い合わせ、失敗した問い合わせの地点だけを失敗にする。
func TestForecastsBatches(t *testing.T) {
	t.Parallel()
	var (
		mu    sync.Mutex
		sizes []int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lats := strings.Split(r.URL.Query().Get("latitude"), ",")
		mu.Lock()
		sizes = append(sizes, len(lats))
		mu.Unlock()
		if lats[0] == "40" { // 2つめの問い合わせ（51番目の地点から）だけ失敗させる
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write(multiPointBody(len(lats)))
	}))
	defer srv.Close()

	var pts []domain.GridPoint
	for i := range 120 {
		pts = append(pts, point(t, 35+float64(i)/10, 139))
	}
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), pts, 1)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sizes) != "[50 50 20]" {
		t.Errorf("request sizes = %v, want [50 50 20]", sizes)
	}
	if len(forecasts) != 70 || len(failed) != 50 {
		t.Fatalf("len(forecasts) = %d, len(failed) = %d, want 70, 50", len(forecasts), len(failed))
	}
	if failed[0] != pts[50] || failed[49] != pts[99] || forecasts[50].Point != pts[100] {
		t.Errorf("failed = %v.., forecasts[50] = %v", failed[0], forecasts[50].Point)
	}
}

func TestForecastsNoPoints(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected request")
	}))
	defer srv.Close()
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), nil, 3)
	if err != nil || forecasts != nil || failed != nil {
		t.Errorf("Forecasts(nil) = %v, %v, %v", forecasts, failed, err)
	}
}

// ジョブが止められたとき（ctx の終わり）は、残りを問い合わせずに err を返す。
func TestForecastsContextCanceled(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(multiPointBody(1))
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, _, err := newClient(srv, time.Second).Forecasts(ctx, []domain.GridPoint{point(t, 35.6, 139.7)}, 1)
	if err == nil {
		t.Error("err = nil, want context canceled")
	}
}

// multiPointBody は、n 地点分の予報の応答（Open-Meteo の形）を作る。
func multiPointBody(n int) []byte {
	items := make([]map[string]any, n)
	for i := range items {
		items[i] = map[string]any{
			"location_id": i,
			"daily":       map[string]any{"time": []string{"2026-12-17"}, "weather_code": []int{i}},
		}
	}
	b, _ := json.Marshal(items)
	return b
}

func assertFloat(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Errorf("%s = %v, want %v", name, deref(got), want)
	}
}

func assertInt(t *testing.T, name string, got *int, want int) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %v, want %v", name, deref(got), want)
	}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// 応答の並びではなく location_id で、問い合わせた地点に結びつける。
func TestForecastsMatchesByLocationID(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[
			{"location_id":1,"daily":{"time":["2026-12-17"],"weather_code":[71]}},
			{"daily":{"time":["2026-12-17"],"weather_code":[63]}}
		]`)
	}))
	defer srv.Close()

	tokyo, sapporo := point(t, 35.6, 139.7), point(t, 43.1, 141.4)
	forecasts, failed, err := newClient(srv, time.Second).Forecasts(t.Context(), []domain.GridPoint{tokyo, sapporo}, 1)
	if err != nil || len(failed) != 0 || len(forecasts) != 2 {
		t.Fatalf("Forecasts() = %v, %v, %v", forecasts, failed, err)
	}
	for _, f := range forecasts {
		want := map[domain.GridPoint]int{tokyo: 63, sapporo: 71}[f.Point]
		assertInt(t, fmt.Sprint(f.Point), f.Days[0].WeatherCode, want)
	}
}

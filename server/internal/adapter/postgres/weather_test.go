package postgres_test

import (
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// 地点ごとの予報の保存（weather-advice のタスク 2.1）。

var (
	tokyo    = domain.GridPoint{Lat: 35.6, Lon: 139.6}
	sapporo  = domain.GridPoint{Lat: 43.1, Lon: 141.4}
	wToday   = civil.Date{Year: 2026, Month: 12, Day: 16}
	fetched1 = time.Date(2026, 12, 15, 19, 30, 0, 0, time.UTC)
)

func f64(v float64) *float64 { return &v }
func i(v int) *int           { return &v }

func testForecast(p domain.GridPoint, from civil.Date, tempMin float64) domain.Forecast {
	days := make([]domain.WeatherDay, 3)
	for n := range days {
		days[n] = domain.WeatherDay{
			Date: from.AddDays(n), WeatherCode: i(61), TempMaxC: f64(10.5), TempMinC: f64(tempMin + float64(n)),
			PrecipitationMM: f64(12.3), PrecipProbabilityPc: i(80), HumidityMeanPc: i(75), HumidityMinPc: i(55),
			UVIndexMax: f64(2.35), ShortwaveSumMJ: f64(8.12), SunshineHours: f64(3.25), WindMaxMS: f64(4.2), GustMaxMS: f64(9.8),
		}
	}
	return domain.Forecast{Point: p, Provider: "open-meteo", FetchedAt: fetched1, Days: days}
}

func TestWeatherRepository_ReplaceAndForecast(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewWeatherRepository(pool)

	if _, ok, err := repo.Forecast(ctx, tokyo); err != nil || ok {
		t.Fatalf("no forecast yet: ok = %v, err = %v", ok, err)
	}

	// 1回目：前の予報はない
	first := testForecast(tokyo, wToday, 3)
	first.Days[0].HumidityMinPc = nil // 提供元が返さない項目は NULL のまま保存する
	prev, saved, err := repo.Replace(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	if len(prev.Days) != 0 {
		t.Errorf("previous = %+v, want none", prev)
	}
	if !saved.SameFrom(first, wToday, 3) || saved.Provider != "open-meteo" || !saved.FetchedAt.Equal(fetched1) || saved.Point != tokyo {
		t.Errorf("saved = %+v, want %+v", saved, first)
	}

	got, ok, err := repo.Forecast(ctx, tokyo)
	if err != nil || !ok {
		t.Fatalf("forecast: ok = %v, err = %v", ok, err)
	}
	if !got.SameFrom(first, wToday, 3) || got.Days[0].HumidityMinPc != nil {
		t.Errorf("forecast = %+v", got)
	}

	// 2回目：日がずれた予報で置き換える。前の予報を返し、前の日の行は残さない
	second := testForecast(tokyo, wToday.AddDays(1), 5)
	second.FetchedAt = fetched1.Add(6 * time.Hour)
	prev, _, err = repo.Replace(ctx, second)
	if err != nil {
		t.Fatal(err)
	}
	if !prev.SameFrom(got, wToday, 3) {
		t.Errorf("previous = %+v, want the first forecast", prev)
	}
	got, _, err = repo.Forecast(ctx, tokyo)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Days) != 3 || got.Days[0].Date != wToday.AddDays(1) || !got.FetchedAt.Equal(second.FetchedAt) {
		t.Errorf("after replace: %+v", got)
	}
}

// DB は小数の桁を丸めて保存する。保存した結果どうしで比べれば、同じ予報は「同じ」になる（助言を毎回作り直さない）。
func TestWeatherRepository_ReplaceReturnsStoredPrecision(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewWeatherRepository(pool)

	raw := testForecast(tokyo, wToday, 3)
	raw.Days[0].TempMinC = f64(3.04) // 保存すると 3.0 になる
	_, saved1, err := repo.Replace(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if *saved1.Days[0].TempMinC != 3.0 {
		t.Errorf("saved temp = %v, want 3.0", *saved1.Days[0].TempMinC)
	}
	raw.Days[0].TempMinC = f64(2.96) // これも 3.0 になる
	prev, saved2, err := repo.Replace(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if !saved2.SameFrom(prev, wToday, 2) {
		t.Errorf("same stored values should be the same: prev %+v, saved %+v", prev.Days[0], saved2.Days[0])
	}
}

func TestWeatherRepository_PointsAndHouseholdsAt(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewWeatherRepository(pool)
	households := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")

	newHousehold := func(region domain.Region) uuid.UUID {
		h, err := households.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "家", Region: region})
		if err != nil {
			t.Fatal(err)
		}
		return h.ID
	}
	a := newHousehold(domain.Region{Prefecture: "東京都", City: "世田谷区"})
	b := newHousehold(domain.Region{Prefecture: "東京都", City: "目黒区"})
	c := newHousehold(domain.Region{Prefecture: "北海道", City: "札幌市"})
	newHousehold(domain.Region{Prefecture: "東京都", City: "杉並区"}) // pending のまま（地点がない）
	activate(t, pool, a, tokyo.Lat, tokyo.Lon)
	activate(t, pool, b, tokyo.Lat, tokyo.Lon) // 近い世帯は同じ地点になる
	activate(t, pool, c, sapporo.Lat, sapporo.Lon)

	points, err := repo.Points(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(points) != 2 || points[0] != tokyo || points[1] != sapporo {
		t.Errorf("points = %+v, want [tokyo sapporo] without duplicates", points)
	}

	at, err := repo.HouseholdsAt(ctx, tokyo)
	if err != nil {
		t.Fatal(err)
	}
	if len(at) != 2 || !((at[0] == a && at[1] == b) || (at[0] == b && at[1] == a)) {
		t.Errorf("households at tokyo = %v, want [%s %s]", at, a, b)
	}
	if none, err := repo.HouseholdsAt(ctx, domain.GridPoint{Lat: 0, Lon: 0}); err != nil || len(none) != 0 || none == nil {
		t.Errorf("households at (0, 0) = %#v, %v, want an empty slice", none, err)
	}
}

func TestWeatherRepository_Prune(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewWeatherRepository(pool)
	households := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	h, err := households.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "家", Region: domain.Region{Prefecture: "東京都", City: "世田谷区"}})
	if err != nil {
		t.Fatal(err)
	}
	activate(t, pool, h.ID, tokyo.Lat, tokyo.Lon)

	// 東京：昨日から3日分（使われている地点）。札幌：どの世帯も使っていない地点
	if _, _, err := repo.Replace(ctx, testForecast(tokyo, wToday.AddDays(-1), 3)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.Replace(ctx, testForecast(sapporo, wToday, -5)); err != nil {
		t.Fatal(err)
	}

	n, err := repo.Prune(ctx, wToday)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 { // 東京の昨日の1行と、札幌の3行
		t.Errorf("pruned = %d, want 4", n)
	}
	got, ok, err := repo.Forecast(ctx, tokyo)
	if err != nil || !ok || len(got.Days) != 2 || got.Days[0].Date != wToday {
		t.Errorf("tokyo after prune = %+v, %v, %v", got, ok, err)
	}
	if _, ok, _ := repo.Forecast(ctx, sapporo); ok {
		t.Error("sapporo should be pruned")
	}
}

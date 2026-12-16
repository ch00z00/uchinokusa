package postgres_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// 世帯の天気の地点と状態（weather-advice のタスク 1.2）。

var setagaya = domain.Region{Prefecture: "東京都", City: "世田谷区"}

// activate は、地点を引いた結果を直接書く（引く処理はタスク 2.3 で作る）。
func activate(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, lat, lon float64) {
	t.Helper()
	_, err := pool.Exec(t.Context(),
		`UPDATE households SET weather_status = 'active', weather_lat = $2, weather_lon = $3, weather_resolved_at = now() WHERE id = $1`, id, lat, lon)
	if err != nil {
		t.Fatal(err)
	}
}

func TestHouseholdRepository_WeatherStatusOnCreate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")

	for _, tc := range []struct {
		name   string
		region domain.Region
		want   domain.WeatherStatus
	}{
		{"地域がそろっていれば、地点を引くのを待つ", setagaya, domain.WeatherPending},
		{"都道府県だけなら、天気を使わない", domain.Region{Prefecture: "東京都"}, domain.WeatherRegionIncomplete},
		{"地域が未設定なら、天気を使わない", domain.Region{}, domain.WeatherRegionIncomplete},
	} {
		h, err := repo.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: tc.region})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if h.WeatherStatus != tc.want || h.WeatherPoint != nil {
			t.Errorf("%s: status = %q, point = %+v, want %q and no point", tc.name, h.WeatherStatus, h.WeatherPoint, tc.want)
		}
	}
}

func TestHouseholdRepository_ListByUserReturnsWeatherPoint(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	h, err := repo.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: setagaya})
	if err != nil {
		t.Fatal(err)
	}
	activate(t, pool, h.ID, 35.6, 139.6)

	got, err := repo.ListByUser(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].WeatherStatus != domain.WeatherActive || got[0].WeatherPoint == nil ||
		*got[0].WeatherPoint != (domain.GridPoint{Lat: 35.6, Lon: 139.6}) {
		t.Errorf("household = %+v (point %+v)", got, got[0].WeatherPoint)
	}
}

// 地域が変わったら、地点を消して、地点を引く前の状態に戻す。地域が変わらなければ、地点を残す。
func TestHouseholdRepository_UpdateResetsWeatherWhenRegionChanges(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	h, err := repo.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: setagaya})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		patch     domain.HouseholdPatch
		want      domain.WeatherStatus
		wantPoint bool
	}{
		{"名前だけの変更では、地点を残す", domain.HouseholdPatch{Name: strPtr("わが家")}, domain.WeatherActive, true},
		{"同じ地域を送り直しても、地点を残す", domain.HouseholdPatch{Prefecture: strPtr("東京都"), City: strPtr("世田谷区")}, domain.WeatherActive, true},
		{"市区町村が変わったら、地点を消して引き直しを待つ", domain.HouseholdPatch{City: strPtr("杉並区")}, domain.WeatherPending, false},
		{"市区町村を消したら、天気を使わない", domain.HouseholdPatch{City: strPtr("")}, domain.WeatherRegionIncomplete, false},
	}
	for _, tt := range tests {
		activate(t, pool, h.ID, 35.6, 139.6) // 各ケースの前に、天気を使っている状態にする
		if _, err := repo.Update(ctx, h.ID, domain.HouseholdPatch{Prefecture: strPtr("東京都"), City: strPtr("世田谷区")}); err != nil {
			t.Fatal(err)
		}
		activate(t, pool, h.ID, 35.6, 139.6)

		got, err := repo.Update(ctx, h.ID, tt.patch)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got.WeatherStatus != tt.want || (got.WeatherPoint != nil) != tt.wantPoint {
			t.Errorf("%s: status = %q, point = %+v, want %q (point: %v)", tt.name, got.WeatherStatus, got.WeatherPoint, tt.want, tt.wantPoint)
		}
		var resolvedAtSet bool
		if err := pool.QueryRow(ctx, `SELECT weather_resolved_at IS NOT NULL FROM households WHERE id = $1`, h.ID).Scan(&resolvedAtSet); err != nil {
			t.Fatal(err)
		}
		if resolvedAtSet != tt.wantPoint {
			t.Errorf("%s: weather_resolved_at set = %v, want %v", tt.name, resolvedAtSet, tt.wantPoint)
		}
	}
}

// 「天気を使っている」とき、かつそのときだけ地点があることを、DB の制約で守る。
func TestHouseholdWeatherConstraints(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	h, err := repo.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: setagaya})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		sql  string
	}{
		{"active なのに地点がない", `UPDATE households SET weather_status = 'active' WHERE id = $1`},
		{"地点があるのに active でない", `UPDATE households SET weather_lat = 35.6, weather_lon = 139.6 WHERE id = $1`},
		{"緯度だけある", `UPDATE households SET weather_status = 'active', weather_lat = 35.6 WHERE id = $1`},
		{"知らない状態", `UPDATE households SET weather_status = 'unknown' WHERE id = $1`},
		{"緯度が範囲の外", `UPDATE households SET weather_status = 'active', weather_lat = 90.5, weather_lon = 0 WHERE id = $1`},
	} {
		if _, err := pool.Exec(ctx, tc.sql, h.ID); err == nil {
			t.Errorf("%s: want a constraint violation", tc.name)
		}
	}

	// 小数1桁の固定小数なので、浮動小数点の誤差があっても同じ地点になる
	if _, err := pool.Exec(ctx, `UPDATE households SET weather_status = 'active', weather_lat = $2, weather_lon = $3 WHERE id = $1`, h.ID, 0.1+0.2, 139.6); err != nil {
		t.Fatal(err)
	}
	var same bool
	if err := pool.QueryRow(ctx, `SELECT weather_lat = 0.3 FROM households WHERE id = $1`, h.ID).Scan(&same); err != nil {
		t.Fatal(err)
	}
	if !same {
		t.Error("weather_lat: 0.1+0.2 should be stored as 0.3")
	}
}

package postgres_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/fakeweather"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

var discardLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

// 世帯の地域から引いた位置の保存と、世帯の作成・変更で位置を引く流れ（weather-advice タスク 2.3）。

func TestHouseholdRepository_SetWeatherPlace(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	pt := domain.GridPoint{Lat: 35.6, Lon: 139.6}

	create := func(region domain.Region) domain.Household {
		t.Helper()
		h, err := repo.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: region})
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	resolvedAt := func(id uuid.UUID) *time.Time {
		t.Helper()
		var at *time.Time
		if err := pool.QueryRow(ctx, `SELECT weather_resolved_at FROM households WHERE id = $1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}

	t.Run("見つかった位置を保存し、一覧でも返す", func(t *testing.T) {
		h := create(setagaya)
		got, ok, err := repo.SetWeatherPlace(ctx, h.ID, setagaya, domain.WeatherActive, &pt)
		if err != nil || !ok {
			t.Fatalf("SetWeatherPlace() ok=%v err=%v", ok, err)
		}
		if got.WeatherStatus != domain.WeatherActive || got.WeatherPoint == nil || *got.WeatherPoint != pt || got.Name != "自宅" {
			t.Errorf("household = %+v", got)
		}
		if resolvedAt(h.ID) == nil {
			t.Error("weather_resolved_at is null")
		}
		list, err := repo.ListByUser(ctx, alice)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			if x.ID == h.ID && (x.WeatherPoint == nil || *x.WeatherPoint != pt) {
				t.Errorf("listed = %+v", x)
			}
		}

		// すでに引いた世帯には、もう書かない（pending のときだけ書く）
		other := domain.GridPoint{Lat: 43.1, Lon: 141.4}
		if _, ok, err := repo.SetWeatherPlace(ctx, h.ID, setagaya, domain.WeatherActive, &other); err != nil || ok {
			t.Errorf("second SetWeatherPlace() ok=%v err=%v, want not written", ok, err)
		}
	})

	t.Run("見つからなければ、位置なしで place_not_found にする", func(t *testing.T) {
		h := create(setagaya)
		got, ok, err := repo.SetWeatherPlace(ctx, h.ID, setagaya, domain.WeatherPlaceNotFound, nil)
		if err != nil || !ok || got.WeatherStatus != domain.WeatherPlaceNotFound || got.WeatherPoint != nil {
			t.Fatalf("SetWeatherPlace() = %+v, ok=%v, err=%v", got, ok, err)
		}
		if resolvedAt(h.ID) == nil {
			t.Error("weather_resolved_at is null (見つからなかった場合も入れる)")
		}
	})

	t.Run("引き当ての間に地域が変わっていたら、書かない", func(t *testing.T) {
		h := create(setagaya)
		if _, err := repo.Update(ctx, h.ID, domain.HouseholdPatch{City: ptrTo("町田市")}); err != nil {
			t.Fatal(err)
		}
		if _, ok, err := repo.SetWeatherPlace(ctx, h.ID, setagaya, domain.WeatherActive, &pt); err != nil || ok {
			t.Fatalf("SetWeatherPlace() ok=%v err=%v, want not written", ok, err)
		}
		list, _ := repo.ListByUser(ctx, alice)
		for _, x := range list {
			if x.ID == h.ID && (x.WeatherStatus != domain.WeatherPending || x.WeatherPoint != nil) {
				t.Errorf("household = %+v, want pending without point", x)
			}
		}
		// 都道府県が変わった場合も同じ
		h2 := create(setagaya)
		if _, err := repo.Update(ctx, h2.ID, domain.HouseholdPatch{Prefecture: ptrTo("北海道")}); err != nil {
			t.Fatal(err)
		}
		if _, ok, _ := repo.SetWeatherPlace(ctx, h2.ID, setagaya, domain.WeatherActive, &pt); ok {
			t.Error("written after the prefecture changed")
		}
	})

	t.Run("地域がそろっていない世帯には書かない", func(t *testing.T) {
		h := create(domain.Region{Prefecture: "東京都"})
		if _, ok, err := repo.SetWeatherPlace(ctx, h.ID, domain.Region{Prefecture: "東京都"}, domain.WeatherActive, &pt); err != nil || ok {
			t.Errorf("SetWeatherPlace() ok=%v err=%v, want not written", ok, err)
		}
	})

	t.Run("ない世帯には書かない", func(t *testing.T) {
		if _, ok, err := repo.SetWeatherPlace(ctx, uuid.Must(uuid.NewV7()), setagaya, domain.WeatherActive, &pt); err != nil || ok {
			t.Errorf("SetWeatherPlace() ok=%v err=%v, want not written", ok, err)
		}
	})
}

// 世帯の作成・地域の変更で、地域から位置を引き、天気の状態を返す（偽物の提供元を使う）。
func TestHouseholdService_ResolvesPlaceFromRegion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	places := app.NewHouseholdPlaceResolver(repo, fakeweather.New(time.Now), discardLogger)
	svc := app.NewHouseholdService(repo, authz, places)
	alice := createUser(t, pool, "uid-alice")

	h, err := svc.Create(ctx, alice, "自宅", ptrTo("東京都"), ptrTo("世田谷区"))
	if err != nil {
		t.Fatal(err)
	}
	if h.WeatherStatus != domain.WeatherActive || h.WeatherPoint == nil || *h.WeatherPoint != fakeweather.Point {
		t.Fatalf("created = %+v, want active at %v", h.Household, fakeweather.Point)
	}

	steps := []struct {
		name   string
		city   string
		status domain.WeatherStatus
	}{
		{"見つからない市区町村", fakeweather.NotFoundCity, domain.WeatherPlaceNotFound},
		{"問い合わせられない（あとで引き直す）", fakeweather.UnavailableCity, domain.WeatherPending},
		{"市区町村を消す", "", domain.WeatherRegionIncomplete},
		{"見つかる市区町村に戻す", "町田市", domain.WeatherActive},
	}
	for _, s := range steps {
		got, err := svc.Update(ctx, alice, h.ID, nil, nil, ptrTo(s.city))
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got.WeatherStatus != s.status || (got.WeatherPoint != nil) != (s.status == domain.WeatherActive) {
			t.Errorf("%s: household = %+v, want %q", s.name, got.Household, s.status)
		}
		// 返した状態は、保存した状態と同じ
		list, _ := repo.ListByUser(ctx, alice)
		if list[0].WeatherStatus != s.status {
			t.Errorf("%s: stored status = %q, want %q", s.name, list[0].WeatherStatus, s.status)
		}
	}

	// pending のままの世帯は、名前だけを変えたときにも引き直す
	if _, err := svc.Update(ctx, alice, h.ID, nil, nil, ptrTo(fakeweather.UnavailableCity)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE households SET region_city = '世田谷区' WHERE id = $1`, h.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Update(ctx, alice, h.ID, ptrTo("わが家"), nil, nil)
	if err != nil || got.WeatherStatus != domain.WeatherActive {
		t.Errorf("rename: household = %+v, err = %v, want active", got.Household, err)
	}
}

// changingProvider は、位置を引いている間に、世帯の地域を変える提供元である（引き当てと地域の変更が重なった場合）。
type changingProvider struct {
	*fakeweather.Provider
	change func()
}

func (p changingProvider) ResolvePlace(ctx context.Context, r domain.Region) (domain.GridPoint, bool, error) {
	p.change()
	return p.Provider.ResolvePlace(ctx, r)
}

func TestHouseholdPlaceResolver_DoesNotOverwriteWithStaleResult(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	repo := postgres.NewHouseholdRepository(pool)
	alice := createUser(t, pool, "uid-alice")
	h, err := repo.CreateWithOwner(ctx, alice, domain.NewHousehold{Name: "自宅", Region: setagaya})
	if err != nil {
		t.Fatal(err)
	}
	provider := changingProvider{fakeweather.New(time.Now), func() {
		if _, err := repo.Update(ctx, h.ID, domain.HouseholdPatch{City: ptrTo("町田市")}); err != nil {
			t.Error(err)
		}
	}}

	got := app.NewHouseholdPlaceResolver(repo, provider, discardLogger).Resolve(ctx, h)
	if got.WeatherStatus != domain.WeatherPending || got.WeatherPoint != nil {
		t.Errorf("Resolve() = %+v, want pending", got)
	}
	list, _ := repo.ListByUser(ctx, alice)
	if list[0].Region.City != "町田市" || list[0].WeatherStatus != domain.WeatherPending || list[0].WeatherPoint != nil {
		t.Errorf("stored = %+v, want 町田市 pending without point (新しい地域で引き直すのを待つ)", list[0])
	}
}

package postgres_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// 置き場所の変化での作り直し（weather-advice タスク 8.6、要件11-5）を、本番と同じプロバイダの組み合わせで、
// 植物と置き場所のサービス・実際の DB に通して確かめる。日次のジョブを待たずに、その場で世帯のメンバーの画面に反映されること、
// 天気の助言は保存済みの予報で作り直すこと（天気の提供元は呼ばない）を確かめる。
func TestPlacementAdvice_WithDatabase(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	pool := pgtest.New(t)
	seedSpecies(t, pool)
	registry, err := advisor.NewRegistry(advisor.Repotting{}, advisor.Weather{Rules: advisor.DefaultWeatherRules}, advisor.Winter{})
	if err != nil {
		t.Fatal(err)
	}
	authz := app.NewAuthorizer(postgres.NewMembershipRepository(pool))
	alice, bob := createUser(t, pool, "uid-alice"), createUser(t, pool, "uid-bob")
	id := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var v uuid.UUID
		if err := pool.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	speciesID := func(slug string) *string {
		s := id(`SELECT id FROM species WHERE slug = $1`, slug).String()
		return &s
	}
	// 世帯の地点には、秋の寒い日の予報だけを保存しておく。天気の提供元は用意しない
	h := id(`INSERT INTO households (name, region_prefecture, region_city, weather_status, weather_lat, weather_lon)
		VALUES ('自宅', '東京都', '世田谷区', 'active', 35.7, 139.7) RETURNING id`)
	addMember(t, pool, h, alice, domain.RoleOwner)
	addMember(t, pool, h, bob, domain.RoleViewer)
	if _, err := pool.Exec(ctx, `INSERT INTO weather_forecasts (grid_lat, grid_lon, forecast_date, provider, fetched_at, temp_max_c, temp_min_c)
		VALUES (35.7, 139.7, '2026-11-20', 'open-meteo', now(), 15, 8)`); err != nil {
		t.Fatal(err)
	}

	jst := time.FixedZone("JST", 9*60*60)
	// servicesAt は、その時刻の、植物・置き場所・今日やること一覧のサービスである
	type services struct {
		plants    *app.PlantService
		locations *app.LocationService
		today     *app.TodayService
	}
	servicesAt := func(at time.Time) services {
		now := func() time.Time { return at }
		suggestions := app.NewSuggestionService(postgres.NewSuggestionRepository(pool), registry, authz, now, discardLogger)
		return services{
			plants:    app.NewPlantService(postgres.NewPlantRepository(pool), authz, suggestions),
			locations: app.NewLocationService(postgres.NewLocationRepository(pool), authz, suggestions),
			today:     app.NewTodayService(postgres.NewTodayRepository(pool), authz, now),
		}
	}
	// adviceFor は、メンバーの今日やること一覧の、まとめの鍵の助言の植物名である。なければ nil
	adviceFor := func(s services, user uuid.UUID, groupKey string) []string {
		t.Helper()
		list, err := s.today.List(ctx, user, h, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list.HouseholdAdvice {
			if a.Suggestion.GroupKey == groupKey {
				names := []string{}
				for _, p := range a.Plants {
					names = append(names, p.Name)
				}
				return names
			}
		}
		return nil
	}
	// expect は、2人のメンバーの画面に、同じ助言が出ていることを確かめる
	expect := func(t *testing.T, s services, groupKey string, want []string) {
		t.Helper()
		for _, user := range []uuid.UUID{alice, bob} {
			if got := adviceFor(s, user, groupKey); !slices.Equal(got, want) {
				t.Errorf("%s for %v = %v, want %v", groupKey, user, got, want)
			}
		}
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("秋の寒い日：屋外に移すとその場で寒さの助言が出て、室内に戻すと消える", func(t *testing.T) {
		s := servicesAt(time.Date(2026, 11, 20, 9, 0, 0, 0, jst))
		balcony, err := s.locations.Create(ctx, alice, h, app.LocationInput{Name: ptrOf("ベランダ"), IsIndoor: ptrOf(false)})
		must(t, err)
		living, err := s.locations.Create(ctx, alice, h, app.LocationInput{Name: ptrOf("リビング"), IsIndoor: ptrOf(true)})
		must(t, err)
		monstera, err := s.plants.Create(ctx, alice, h, domain.PlantInput{Name: ptrOf("モンステラ"), SpeciesID: speciesID("monstera-deliciosa"), LocationID: ptrOf(living.ID.String())})
		must(t, err)
		expect(t, s, "weather:cold_outdoor", nil)

		_, err = s.plants.Update(ctx, alice, monstera.ID, domain.PlantInput{LocationID: ptrOf(balcony.ID.String())})
		must(t, err)
		expect(t, s, "weather:cold_outdoor", []string{"モンステラ"})

		_, err = s.plants.Update(ctx, alice, monstera.ID, domain.PlantInput{LocationID: ptrOf(living.ID.String())})
		must(t, err)
		expect(t, s, "weather:cold_outdoor", nil)
	})

	t.Run("冬：植物と置き場所のどの変化でも、冬の警告をその場で作り直す", func(t *testing.T) {
		s := servicesAt(time.Date(2026, 12, 25, 9, 0, 0, 0, jst)) // この日の予報はないが、冬の警告は出る
		const winter = "winter:winter_indoor"
		terrace, err := s.locations.Create(ctx, alice, h, app.LocationInput{Name: ptrOf("テラス"), IsIndoor: ptrOf(true)})
		must(t, err)
		pachira, err := s.plants.Create(ctx, alice, h, domain.PlantInput{Name: ptrOf("パキラ"), SpeciesID: speciesID("pachira-glabra"), LocationID: ptrOf(terrace.ID.String())})
		must(t, err)
		expect(t, s, winter, nil)

		// 置き場所を屋外に変えると、そこにある植物に出て、室内に戻すと消える
		_, err = s.locations.Update(ctx, alice, terrace.ID, app.LocationInput{IsIndoor: ptrOf(false)})
		must(t, err)
		expect(t, s, winter, []string{"パキラ"})

		// 屋外の置き場所つきで登録すると、その植物も加わる
		gajumaru, err := s.plants.Create(ctx, alice, h, domain.PlantInput{Name: ptrOf("ガジュマル"), SpeciesID: speciesID("ficus-microcarpa"), LocationID: ptrOf(terrace.ID.String())})
		must(t, err)
		expect(t, s, winter, []string{"ガジュマル", "パキラ"})

		// アーカイブすると外れ、戻すとまた加わる
		_, err = s.plants.Archive(ctx, alice, gajumaru.ID)
		must(t, err)
		expect(t, s, winter, []string{"パキラ"})
		_, err = s.plants.Unarchive(ctx, alice, gajumaru.ID)
		must(t, err)
		expect(t, s, winter, []string{"ガジュマル", "パキラ"})

		// 冬でも戸外で冬越しできる種類に変えると外れる
		_, err = s.plants.Update(ctx, alice, pachira.ID, domain.PlantInput{SpeciesID: speciesID("schefflera")})
		must(t, err)
		expect(t, s, winter, []string{"ガジュマル"})

		// 置き場所を室内に戻すと消える
		_, err = s.locations.Update(ctx, alice, terrace.ID, app.LocationInput{IsIndoor: ptrOf(true)})
		must(t, err)
		expect(t, s, winter, nil)
		_, err = s.locations.Update(ctx, alice, terrace.ID, app.LocationInput{IsIndoor: ptrOf(false)})
		must(t, err)
		expect(t, s, winter, []string{"ガジュマル"})

		// 置き場所を消すと、植物は置き場所未設定になり、消える
		must(t, s.locations.Delete(ctx, alice, terrace.ID))
		expect(t, s, winter, nil)
	})

	t.Run("冬：植物を削除すると、対象から外れ、なくなれば消える", func(t *testing.T) {
		s := servicesAt(time.Date(2026, 12, 26, 9, 0, 0, 0, jst))
		const winter = "winter:winter_indoor"
		yard, err := s.locations.Create(ctx, alice, h, app.LocationInput{Name: ptrOf("庭"), IsIndoor: ptrOf(false)})
		must(t, err)
		gajumaru, err := s.plants.Create(ctx, alice, h, domain.PlantInput{Name: ptrOf("ガジュマル2"), SpeciesID: speciesID("ficus-microcarpa"), LocationID: ptrOf(yard.ID.String())})
		must(t, err)
		expect(t, s, winter, []string{"ガジュマル2"})
		must(t, s.plants.Delete(ctx, alice, gajumaru.ID))
		expect(t, s, winter, nil)
	})
}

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
	"github.com/ch00z00/uchinokusa/server/internal/job"
)

// 冬の取り込みの警告（weather-advice タスク 8.4）を、本番と同じプロバイダの組み合わせで、日次のジョブと実際の DB に通して確かめる。
// 世帯の地域が未設定（予報がない）でも出ること、見送りはその日だけで翌日にはまた出ること、ほかのメンバーには出続けること、
// 「この冬は再表示しない」（タスク 8.5）、プッシュ通知を送らないことを確かめる（要件10-1・10-6・10-7・10-8）。
func TestWinterAdvice_WithDatabase(t *testing.T) {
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
	h := id(`INSERT INTO households (name) VALUES ('自宅') RETURNING id`) // 地域が未設定なので、予報はない
	addMember(t, pool, h, alice, domain.RoleOwner)
	addMember(t, pool, h, bob, domain.RoleViewer)
	balcony := id(`INSERT INTO locations (household_id, name, is_indoor) VALUES ($1, 'ベランダ', false) RETURNING id`, h)
	living := id(`INSERT INTO locations (household_id, name, is_indoor) VALUES ($1, 'リビング', true) RETURNING id`, h)
	plant := func(name, slug string, loc uuid.UUID) {
		t.Helper()
		if _, err := pool.Exec(ctx, `INSERT INTO plants (household_id, name, location_id, species_id)
			VALUES ($1, $2, $3, (SELECT id FROM species WHERE slug = $4))`, h, name, loc, slug); err != nil {
			t.Fatal(err)
		}
	}
	plant("モンステラ", "monstera-deliciosa", balcony)
	plant("ガジュマル", "ficus-microcarpa", balcony)
	plant("シェフレラ", "schefflera", balcony)     // 冬でも戸外で冬越しできる種類には出さない
	plant("ポトス", "epipremnum-aureum", living) // 室内の植物には出さない

	jst := time.FixedZone("JST", 9*60*60)
	// runDaily は、その日の朝に日次のジョブを動かす
	runDaily := func(at time.Time) *app.SuggestionService {
		t.Helper()
		svc := app.NewSuggestionService(postgres.NewSuggestionRepository(pool), registry, authz, func() time.Time { return at }, discardLogger)
		if _, err := job.NewDailyAdvice(registry, postgres.NewPlantRepository(pool), svc).Run(ctx); err != nil {
			t.Fatal(err)
		}
		return svc
	}
	// winterFor は、その日のメンバーの今日やること一覧の、冬の警告（ID・理由・植物名）である。なければ植物名は nil
	type warning struct {
		id     uuid.UUID
		reason string
		plants []string
	}
	winterFor := func(at time.Time, user uuid.UUID) warning {
		t.Helper()
		list, err := app.NewTodayService(postgres.NewTodayRepository(pool), authz, func() time.Time { return at }).List(ctx, user, h, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range list.HouseholdAdvice {
			if a.Suggestion.GroupKey == "winter:winter_indoor" {
				w := warning{id: a.Suggestion.ID, reason: string(a.Suggestion.ReasonParams), plants: []string{}}
				for _, p := range a.Plants {
					w.plants = append(w.plants, p.Name)
				}
				return w
			}
		}
		return warning{}
	}

	dec24 := time.Date(2026, 12, 24, 6, 0, 0, 0, jst)
	svc := runDaily(dec24)
	first := winterFor(dec24, alice)
	if !slices.Equal(first.plants, []string{"ガジュマル", "モンステラ"}) || first.reason != `{"seasonEnd": 2, "seasonStart": 12}` {
		t.Fatalf("alice on 12-24 = %+v", first)
	}

	t.Run("見送ったメンバーには、その日のうちは示さず、ほかのメンバーには出続ける", func(t *testing.T) {
		if _, err := svc.Dismiss(ctx, bob, first.id, domain.DismissInput{}); err != nil { // 閲覧者も見送れる
			t.Fatal(err)
		}
		runDaily(dec24.Add(3 * time.Hour)) // 同じ日に作り直しても、見送りは効いたまま
		if got := winterFor(dec24, bob); got.plants != nil {
			t.Errorf("bob on 12-24 = %+v, want hidden", got)
		}
		if got := winterFor(dec24, alice); !slices.Equal(got.plants, first.plants) {
			t.Errorf("alice on 12-24 = %+v", got)
		}
	})
	t.Run("翌日には、見送ったメンバーにもまた示す", func(t *testing.T) {
		dec25 := dec24.AddDate(0, 0, 1)
		runDaily(dec25)
		got := winterFor(dec25, bob)
		if !slices.Equal(got.plants, []string{"ガジュマル", "モンステラ"}) || got.id == first.id {
			t.Errorf("bob on 12-25 = %+v, want a new warning", got)
		}
	})
	t.Run("「この冬は再表示しない」を選んだメンバーには、そのときの植物を冬の最後の日まで示さない（要件10-7）", func(t *testing.T) {
		dec25 := dec24.AddDate(0, 0, 1)
		svc := runDaily(dec25)
		if _, err := svc.Dismiss(ctx, alice, winterFor(dec25, alice).id, domain.DismissInput{MuteThisSeason: true}); err != nil {
			t.Fatal(err)
		}
		dec26 := dec25.AddDate(0, 0, 1)
		runDaily(dec26)
		if got := winterFor(dec26, alice); got.plants != nil {
			t.Errorf("alice on 12-26 = %+v, want hidden", got)
		}
		if got := winterFor(dec26, bob); !slices.Equal(got.plants, []string{"ガジュマル", "モンステラ"}) {
			t.Errorf("bob on 12-26 = %+v, want shown", got)
		}
		// あとで対象になった植物だけは示す
		plant("パキラ", "pachira-glabra", balcony)
		dec27 := dec26.AddDate(0, 0, 1)
		runDaily(dec27)
		if got := winterFor(dec27, alice); !slices.Equal(got.plants, []string{"パキラ"}) {
			t.Errorf("alice on 12-27 = %+v, want only the new plant", got)
		}
		// 冬の最後の日まで効く
		feb28 := time.Date(2027, 2, 28, 6, 0, 0, 0, jst)
		runDaily(feb28)
		if got := winterFor(feb28, alice); !slices.Equal(got.plants, []string{"パキラ"}) {
			t.Errorf("alice on 02-28 = %+v, want only the new plant", got)
		}
	})
	t.Run("冬が明けたら出さない", func(t *testing.T) {
		mar1 := time.Date(2027, 3, 1, 6, 0, 0, 0, jst)
		runDaily(mar1)
		if got := winterFor(mar1, alice); got.plants != nil {
			t.Errorf("alice on 03-01 = %+v, want none", got)
		}
	})
	t.Run("次の冬には、また示す", func(t *testing.T) {
		dec1 := time.Date(2027, 12, 1, 6, 0, 0, 0, jst)
		runDaily(dec1)
		if got := winterFor(dec1, alice); !slices.Equal(got.plants, []string{"ガジュマル", "パキラ", "モンステラ"}) {
			t.Errorf("alice on 2027-12-01 = %+v", got)
		}
	})
	t.Run("冬の警告のために、プッシュ通知を送らない", func(t *testing.T) {
		var queued int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM notification_outbox`).Scan(&queued); err != nil {
			t.Fatal(err)
		}
		if queued != 0 {
			t.Errorf("notification_outbox = %d rows, want none for the winter warning", queued)
		}
	})
}

package postgres_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// まとめた助言と、メンバーごとの非表示（weather-advice のタスク 8.2、要件11）の結合テスト。

// group は、home の、on の日のまとめた助言（保存する前の形）である。
func (f suggestionFixture) group(groupKey string, on civil.Date, reason string) domain.Suggestion {
	return domain.Suggestion{
		HouseholdID: f.home, ProviderID: "weather.v1", Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		MessageKey: "weather.heat_outdoor", MessageParams: json.RawMessage(`{}`),
		ReasonKey: "weather.heat_outdoor.reason", ReasonParams: json.RawMessage(reason),
		ValidFrom: on, ValidUntil: on, DedupeKey: groupKey + ":" + on.String(), GroupKey: groupKey, Status: domain.SuggestionPending,
	}
}

func (f suggestionFixture) saveGroup(s domain.Suggestion, plants ...uuid.UUID) domain.Suggestion {
	f.t.Helper()
	saved, _, err := f.suggestions.SaveGroup(f.ctx, s, plants)
	if err != nil {
		f.t.Fatal(err)
	}
	return saved
}

// targets は、まとめた助言の対象の植物を、ID の順に返す。
func (f suggestionFixture) targets(id uuid.UUID) []uuid.UUID {
	f.t.Helper()
	rows, err := f.pool.Query(f.ctx, `SELECT plant_id FROM suggestion_targets WHERE suggestion_id = $1 ORDER BY plant_id`, id)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var p uuid.UUID
		if err := rows.Scan(&p); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestSuggestionRepository_SaveGroup(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture(t)
	heat := f.group("weather:heat_outdoor", nov(6), `{"tempMax": 36}`)

	var first domain.Suggestion
	w := watchChanges(t, f.pool)
	assertChanges(t, w, func() []change {
		saved, changed, err := f.suggestions.SaveGroup(f.ctx, heat, []uuid.UUID{f.monsteraPlant, f.pothosPlant})
		if err != nil || !changed {
			t.Fatalf("changed = %v, err = %v", changed, err)
		}
		first = saved
		// まとめた助言は植物を持たないので、変更通知の植物も空にする
		return []change{{f.home, domain.ChangeSuggestion, saved.ID, domain.ChangeCreated, uuid.Nil}}
	})
	if first.ID == uuid.Nil || first.GroupKey != "weather:heat_outdoor" || first.PlantID != uuid.Nil || first.Status != domain.SuggestionPending {
		t.Errorf("saved = %+v", first)
	}
	if got, want := f.targets(first.ID), sortedIDs(f.monsteraPlant, f.pothosPlant); !slices.Equal(got, want) {
		t.Errorf("targets = %v, want %v", got, want)
	}

	t.Run("内容も対象も同じなら、変わらず、知らせない", func(t *testing.T) {
		w := watchChanges(t, f.pool)
		assertChanges(t, w, func() []change {
			saved, changed, err := f.suggestions.SaveGroup(f.ctx, heat, []uuid.UUID{f.pothosPlant, f.monsteraPlant})
			if err != nil || changed || saved.ID != first.ID {
				t.Errorf("id = %s, changed = %v, err = %v", saved.ID, changed, err)
			}
			return nil
		})
	})

	t.Run("対象が変われば、同じ1件のまま入れ替えて知らせる", func(t *testing.T) {
		w := watchChanges(t, f.pool)
		assertChanges(t, w, func() []change {
			saved, changed, err := f.suggestions.SaveGroup(f.ctx, heat, []uuid.UUID{f.pothosPlant})
			if err != nil || !changed || saved.ID != first.ID {
				t.Errorf("id = %s, changed = %v, err = %v", saved.ID, changed, err)
			}
			return []change{{f.home, domain.ChangeSuggestion, first.ID, domain.ChangeUpdated, uuid.Nil}}
		})
		if got := f.targets(first.ID); !slices.Equal(got, []uuid.UUID{f.pothosPlant}) {
			t.Errorf("targets = %v", got)
		}
	})

	t.Run("理由（予報の値）が変われば、内容を新しくして知らせる", func(t *testing.T) {
		hotter := f.group("weather:heat_outdoor", nov(6), `{"tempMax": 37}`)
		saved, changed, err := f.suggestions.SaveGroup(f.ctx, hotter, []uuid.UUID{f.pothosPlant})
		if err != nil || !changed || saved.ID != first.ID || string(saved.ReasonParams) != `{"tempMax": 37}` {
			t.Errorf("saved = %+v, changed = %v, err = %v", saved, changed, err)
		}
	})

	t.Run("撤回したあとにまたあてはまれば、同じ1件を未回答に戻す", func(t *testing.T) {
		f.exec(`UPDATE suggestions SET status = 'expired' WHERE id = $1`, first.ID)
		saved, changed, err := f.suggestions.SaveGroup(f.ctx, heat, []uuid.UUID{f.pothosPlant})
		if err != nil || !changed || saved.ID != first.ID || saved.Status != domain.SuggestionPending {
			t.Errorf("saved = %+v, changed = %v, err = %v", saved, changed, err)
		}
	})

	t.Run("対象が空（nil）なら、対象をすべて外す", func(t *testing.T) {
		other := f.saveGroup(f.group("weather:wind_outdoor", nov(6), `{}`), f.monsteraPlant)
		if _, changed, err := f.suggestions.SaveGroup(f.ctx, f.group("weather:wind_outdoor", nov(6), `{}`), nil); err != nil || !changed {
			t.Fatalf("changed = %v, err = %v", changed, err)
		}
		if got := f.targets(other.ID); len(got) != 0 {
			t.Errorf("targets = %v, want none", got)
		}
	})

	t.Run("翌日は、別の1件になる", func(t *testing.T) {
		next := f.saveGroup(f.group("weather:heat_outdoor", nov(7), `{"tempMax": 36}`), f.monsteraPlant)
		if next.ID == first.ID {
			t.Error("the next day's advice reused the same row")
		}
	})
}

func TestSuggestionRepository_RetractGroups(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture(t)
	heat := f.saveGroup(f.group("weather:heat_outdoor", nov(6), `{}`), f.monsteraPlant)
	wind := f.saveGroup(f.group("weather:wind_outdoor", nov(6), `{}`), f.monsteraPlant)
	yesterday := f.saveGroup(f.group("weather:wind_outdoor", nov(5), `{}`), f.monsteraPlant)
	winter := f.group("winter:winter_indoor", nov(6), `{}`)
	winter.ProviderID = "winter.v1"
	winter = f.saveGroup(winter, f.monsteraPlant)
	perPlant := f.weatherAdvice("per-plant", f.monsteraPlant, nov(6)) // まとめない提案

	w := watchChanges(t, f.pool)
	assertChanges(t, w, func() []change {
		if err := f.suggestions.RetractGroups(f.ctx, f.home, "weather.v1", nov(6), []string{heat.DedupeKey}); err != nil {
			t.Fatal(err)
		}
		return []change{{f.home, domain.ChangeSuggestion, wind.ID, domain.ChangeUpdated, uuid.Nil}}
	})
	// 撤回するのは、そのプロバイダの、その日に始まるまとめた助言で、今回作らなかったものだけ
	for id, want := range map[uuid.UUID]string{
		heat.ID: "pending", wind.ID: "expired", yesterday.ID: "pending", winter.ID: "pending", perPlant.ID: "pending",
	} {
		if got := f.status(id); got != want {
			t.Errorf("%v: status = %s, want %s", id, got, want)
		}
	}

	t.Run("残すキーがなければ、その日のまとめた助言をすべて撤回する", func(t *testing.T) {
		if err := f.suggestions.RetractGroups(f.ctx, f.home, "weather.v1", nov(6), nil); err != nil {
			t.Fatal(err)
		}
		if got := f.status(heat.ID); got != "expired" {
			t.Errorf("status = %s, want expired", got)
		}
	})
}

// まとめた助言は世帯で1件なので、植物にもタスクにも結びつけられない（データベースの制約で守る）。
func TestSuggestions_GroupHasNoPlant(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture(t)
	_, err := f.pool.Exec(f.ctx, `INSERT INTO suggestions (household_id, plant_id, provider_id, kind, action, message_key, reason_key, valid_from, valid_until, dedupe_key, group_key)
		VALUES ($1, $2, 'weather.v1', 'do', 'info', 'm', 'r', '2026-11-04', '2026-11-04', 'weather:heat_outdoor:2026-11-04', 'weather:heat_outdoor')`, f.home, f.monsteraPlant)
	if err == nil {
		t.Error("a grouped suggestion with a plant was accepted, want a check violation")
	}
}

func TestSuggestionRepository_Scope(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture(t)
	grouped := f.saveGroup(f.group("weather:heat_outdoor", nov(6), `{}`), f.monsteraPlant)
	plain := f.save(f.repotting("plain"))

	if hh, key, err := f.suggestions.Scope(f.ctx, grouped.ID); err != nil || hh != f.home || key != "weather:heat_outdoor" {
		t.Errorf("grouped: household = %s, key = %q, err = %v", hh, key, err)
	}
	if hh, key, err := f.suggestions.Scope(f.ctx, plain.ID); err != nil || hh != f.home || key != "" {
		t.Errorf("plain: household = %s, key = %q, err = %v", hh, key, err)
	}
	if _, _, err := f.suggestions.Scope(f.ctx, uuid.Must(uuid.NewV7())); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
}

func TestSuggestionRepository_Hide(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture(t)
	heat := f.saveGroup(f.group("weather:heat_outdoor", nov(6), `{}`), f.monsteraPlant, f.pothosPlant)
	hiddenUntil := func(user, plant uuid.UUID) string {
		t.Helper()
		var d string
		f.queryRow(`SELECT COALESCE((SELECT hidden_until::text FROM advice_hides WHERE user_id = $1 AND plant_id = $2 AND group_key = 'weather:heat_outdoor'), '')`, user, plant).scan(&d)
		return d
	}

	w := watchChanges(t, f.pool)
	assertChanges(t, w, func() []change {
		got, err := f.suggestions.Hide(f.ctx, f.home, heat.ID, f.sakura, nov(6))
		if err != nil {
			t.Fatal(err)
		}
		// 提案の状態は変えない（ほかのメンバーには出続ける）
		if got.ID != heat.ID || got.Status != domain.SuggestionPending || got.RespondedBy.Valid {
			t.Errorf("hidden = %+v", got)
		}
		// 見送ったメンバーのほかの端末の表示をそろえるため、知らせる
		return []change{{f.home, domain.ChangeSuggestion, heat.ID, domain.ChangeUpdated, uuid.Nil}}
	})
	if f.status(heat.ID) != "pending" {
		t.Errorf("status = %s, want pending", f.status(heat.ID))
	}
	for _, p := range []uuid.UUID{f.monsteraPlant, f.pothosPlant} {
		if got := hiddenUntil(f.sakura, p); got != "2026-11-06" {
			t.Errorf("hidden until = %q, want 2026-11-06", got)
		}
	}

	t.Run("非表示の最後の日は、遅いほうにする", func(t *testing.T) {
		if _, err := f.suggestions.Hide(f.ctx, f.home, heat.ID, f.sakura, nov(30)); err != nil {
			t.Fatal(err)
		}
		if _, err := f.suggestions.Hide(f.ctx, f.home, heat.ID, f.sakura, nov(6)); err != nil {
			t.Fatal(err)
		}
		if got := hiddenUntil(f.sakura, f.monsteraPlant); got != "2026-11-30" {
			t.Errorf("hidden until = %q, want 2026-11-30", got)
		}
	})

	t.Run("撤回した助言は見送れない", func(t *testing.T) {
		gone := f.saveGroup(f.group("weather:wind_outdoor", nov(6), `{}`), f.monsteraPlant)
		f.exec(`UPDATE suggestions SET status = 'expired' WHERE id = $1`, gone.ID)
		_, err := f.suggestions.Hide(f.ctx, f.home, gone.ID, f.sakura, nov(6))
		var conflict *domain.ConflictError
		if !errors.As(err, &conflict) || conflict.Code != domain.ConflictAlreadyResponded {
			t.Errorf("err = %v, want already_responded", err)
		}
	})

	t.Run("ほかの世帯の提案は見つからない", func(t *testing.T) {
		if _, err := f.suggestions.Hide(f.ctx, f.other, heat.ID, f.sakura, nov(6)); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}

// まとめた助言は、メンバーごとの非表示を除いて今日やること一覧で返すので、提案の一覧には含めない。
func TestSuggestionRepository_ListActive_ExcludesGroups(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture(t)
	f.saveGroup(f.group("weather:heat_outdoor", nov(6), `{}`), f.monsteraPlant)
	plain := f.weatherAdvice("plain", f.monsteraPlant, nov(6))
	got, err := f.suggestions.ListActive(f.ctx, f.home, nov(6))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != plain.ID {
		t.Errorf("active = %+v, want only the plain suggestion", got)
	}
}

func TestTodayRepository_HouseholdAdvice(t *testing.T) {
	t.Parallel()
	f := newTodayFixture(t)
	sakura, kaito := uuid.MustParse(f.user()), uuid.MustParse(f.user())
	addGroup := func(household uuid.UUID, groupKey, status, from, until string, plants ...uuid.UUID) uuid.UUID {
		t.Helper()
		id := uuid.MustParse(f.id(`INSERT INTO suggestions (household_id, provider_id, kind, action, message_key, reason_key, valid_from, valid_until, status, dedupe_key, group_key)
			VALUES ($1, 'weather.v1', 'do', 'info', 'weather.heat_outdoor', 'r', $2::date, $3::date, $4, $5::text || ':' || $2::text, $5::text)`, household, from, until, status, groupKey))
		for _, p := range plants {
			f.exec(`INSERT INTO suggestion_targets (suggestion_id, plant_id, household_id) VALUES ($1, $2, $3)`, id, p, household)
		}
		return id
	}
	hide := func(user, plant uuid.UUID, groupKey, until string) {
		t.Helper()
		f.exec(`INSERT INTO advice_hides (user_id, household_id, plant_id, group_key, hidden_until) VALUES ($1, $2, $3, $4, $5)`, user, f.home, plant, groupKey, until)
	}
	archived := f.create("アーカイブした植物2", domain.PlantProfile{})
	f.exec(`UPDATE plants SET archived_at = now() WHERE id = $1`, archived.ID)

	heat := addGroup(f.home, "weather:heat_outdoor", "pending", "2026-11-04", "2026-11-04", f.monsteraPlant, f.pothosPlant, archived.ID)
	wind := addGroup(f.home, "weather:wind_outdoor", "pending", "2026-11-04", "2026-11-04", f.monsteraPlant)
	addGroup(f.home, "weather:cold_outdoor", "expired", "2026-11-04", "2026-11-04", f.monsteraPlant) // 撤回した
	addGroup(f.home, "weather:heat_outdoor", "pending", "2026-11-03", "2026-11-03", f.monsteraPlant) // 昨日の
	addGroup(f.home, "weather:heat_outdoor", "pending", "2026-11-05", "2026-11-05", f.monsteraPlant) // 明日の
	otherPlant := uuid.MustParse(f.plant(f.other.String(), nil))
	addGroup(f.other, "weather:heat_outdoor", "pending", "2026-11-04", "2026-11-04", otherPlant) // ほかの世帯
	f.exec(`INSERT INTO suggestions (household_id, plant_id, provider_id, kind, action, message_key, reason_key, valid_from, valid_until, dedupe_key)
		VALUES ($1, $2, 'weather.v1', 'do', 'info', 'weather.heat_outdoor', 'r', '2026-11-04', '2026-11-04', 'plain')`, f.home, f.monsteraPlant) // まとめない提案

	hide(sakura, f.monsteraPlant, "weather:heat_outdoor", "2026-11-04") // さくらは、暑さのモンステラを今日まで見送った
	hide(sakura, f.pothosPlant, "weather:heat_outdoor", "2026-11-03")   // 昨日までの見送りは、今日は効かない
	hide(sakura, f.monsteraPlant, "weather:wind_outdoor", "2026-12-31") // 風は、さくらには植物が残らない
	hide(kaito, f.pothosPlant, "weather:cold_outdoor", "2026-12-31")    // ほかの規則の見送りは、暑さに効かない

	names := func(a domain.HouseholdAdvice) []string {
		out := make([]string, len(a.Plants))
		for i, p := range a.Plants {
			out[i] = p.Name
		}
		return out
	}
	t.Run("見送ったメンバーには、見送った植物を除く", func(t *testing.T) {
		got, err := f.today.HouseholdAdvice(f.ctx, f.home, sakura, todayDate)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Suggestion.ID != heat || got[0].Suggestion.GroupKey != "weather:heat_outdoor" ||
			!slices.Equal(names(got[0]), []string{"ポトス"}) || got[0].Plants[0].ID != f.pothosPlant {
			t.Errorf("sakura = %+v", got)
		}
	})
	t.Run("ほかのメンバーには、すべての植物を名前の順に示す", func(t *testing.T) {
		got, err := f.today.HouseholdAdvice(f.ctx, f.home, kaito, todayDate)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].Suggestion.ID != heat || got[1].Suggestion.ID != wind {
			t.Fatalf("kaito = %+v", got)
		}
		if !slices.Equal(names(got[0]), []string{"ポトス", "モンステラ"}) || !slices.Equal(names(got[1]), []string{"モンステラ"}) {
			t.Errorf("plants = %v, %v", names(got[0]), names(got[1]))
		}
	})
}

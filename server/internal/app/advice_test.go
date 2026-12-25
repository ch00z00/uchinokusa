package app_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// fakeAdvice は、app.AdviceEvaluator の偽物である。呼ばれたきっかけを記録する。
type fakeAdvice struct {
	events     []app.AdviceEvent
	households []householdEvaluation
}

// householdEvaluation は、世帯の評価の呼び出しである。
type householdEvaluation struct {
	household uuid.UUID
	trigger   advisor.Trigger
}

func (f *fakeAdvice) Evaluate(_ context.Context, ev app.AdviceEvent) []domain.Suggestion {
	f.events = append(f.events, ev)
	return nil
}

func (f *fakeAdvice) EvaluateHousehold(_ context.Context, householdID uuid.UUID, trigger advisor.Trigger) {
	f.households = append(f.households, householdEvaluation{household: householdID, trigger: trigger})
}

func TestPlantService_Create_EvaluatesAdvice(t *testing.T) {
	t.Parallel()

	t.Run("登録した植物で、plant_created の提案を評価する", func(t *testing.T) {
		t.Parallel()
		f := newPlantFixture()
		p, err := f.svc.Create(t.Context(), f.editor, f.household, domain.PlantInput{Name: ptr("パキラ"), AcquiredOn: ptr("2026-11-01")})
		if err != nil {
			t.Fatal(err)
		}
		if want := []app.AdviceEvent{{Trigger: advisor.TriggerPlantCreated, PlantID: p.ID}}; !reflect.DeepEqual(f.advice.events, want) {
			t.Errorf("events = %+v, want %+v", f.advice.events, want)
		}
	})

	t.Run("登録できなければ、評価しない", func(t *testing.T) {
		t.Parallel()
		f := newPlantFixture()
		if _, err := f.svc.Create(t.Context(), f.editor, f.household, domain.PlantInput{}); err == nil {
			t.Fatal("err = nil")
		}
		if len(f.advice.events) != 0 {
			t.Errorf("events = %+v", f.advice.events)
		}
	})
}

func TestCareTaskService_EvaluatesAdvice(t *testing.T) {
	t.Parallel()
	dueChanged := func(f taskFixture, task uuid.UUID) []app.AdviceEvent {
		return []app.AdviceEvent{{Trigger: advisor.TriggerTaskDueChanged, PlantID: f.plant, TaskID: task}}
	}

	t.Run("作ったタスクで評価する", func(t *testing.T) {
		t.Parallel()
		f := newTaskFixture()
		task, err := f.svc.Create(t.Context(), f.editor, f.plant, domain.CareTaskInput{Kind: ptr("repotting"), Interval: &domain.IntervalInput{Value: 24, Unit: "month"}, NextDueOn: ptr("2027-07-20")})
		if err != nil {
			t.Fatal(err)
		}
		if want := dueChanged(f, task.ID); !reflect.DeepEqual(f.advice.events, want) {
			t.Errorf("events = %+v, want %+v", f.advice.events, want)
		}
	})

	t.Run("予定日を変えたら評価する", func(t *testing.T) {
		t.Parallel()
		f := newTaskFixture()
		if _, err := f.svc.Update(t.Context(), f.editor, f.watering, domain.CareTaskInput{NextDueOn: ptr("2027-07-20")}); err != nil {
			t.Fatal(err)
		}
		if want := dueChanged(f, f.watering); !reflect.DeepEqual(f.advice.events, want) {
			t.Errorf("events = %+v, want %+v", f.advice.events, want)
		}
	})

	t.Run("予定日を変えなければ評価しない", func(t *testing.T) {
		t.Parallel()
		f := newTaskFixture()
		if _, err := f.svc.Update(t.Context(), f.editor, f.watering, domain.CareTaskInput{ConditionText: ptr("乾いたら")}); err != nil {
			t.Fatal(err)
		}
		if len(f.advice.events) != 0 {
			t.Errorf("events = %+v", f.advice.events)
		}
	})

	// 一時停止・削除したタスクにはプロバイダが何も返さないので、前の警告が撤回される
	for _, tt := range []struct {
		name string
		op   func(taskFixture) error
	}{
		{"一時停止したら評価する", func(f taskFixture) error { _, err := f.svc.Pause(t.Context(), f.editor, f.watering); return err }},
		{"削除したら評価する", func(f taskFixture) error { return f.svc.Delete(t.Context(), f.editor, f.watering) }},
		{"再開したら評価する", func(f taskFixture) error {
			if _, err := f.svc.Pause(t.Context(), f.editor, f.watering); err != nil {
				return err
			}
			f.advice.events = nil
			_, err := f.svc.Resume(t.Context(), f.editor, f.watering)
			return err
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newTaskFixture()
			if err := tt.op(f); err != nil {
				t.Fatal(err)
			}
			if want := dueChanged(f, f.watering); !reflect.DeepEqual(f.advice.events, want) {
				t.Errorf("events = %+v, want %+v", f.advice.events, want)
			}
		})
	}
}

// TestPlantService_EvaluatesPlacement は、植物の置き場所・種類が変わったら、世帯の天気の助言と冬の警告を作り直すことを確かめる
// （weather-advice 要件11-5）。まとめた助言は、ほかの植物とあわせて1件にするので、世帯をまとめて評価する。
func TestPlantService_EvaluatesPlacement(t *testing.T) {
	t.Parallel()
	location := uuid.Must(uuid.NewV7()).String()
	species := uuid.Must(uuid.NewV7()).String()
	placement := func(f plantFixture) []householdEvaluation {
		return []householdEvaluation{{household: f.household, trigger: advisor.TriggerPlacementChanged}}
	}

	for _, tt := range []struct {
		name string
		op   func(plantFixture) error
		want bool
	}{
		{"置き場所つきで登録したら評価する", func(f plantFixture) error {
			_, err := f.svc.Create(t.Context(), f.editor, f.household, domain.PlantInput{Name: ptr("パキラ"), LocationID: &location})
			return err
		}, true},
		{"置き場所なしで登録したら評価しない", func(f plantFixture) error {
			_, err := f.svc.Create(t.Context(), f.editor, f.household, domain.PlantInput{Name: ptr("パキラ"), SpeciesID: &species})
			return err
		}, false},
		{"置き場所を変えたら評価する", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{LocationID: &location})
			return err
		}, true},
		{"置き場所を未設定に戻したら評価する", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{LocationID: ptr("")})
			return err
		}, true},
		{"種類を変えたら評価する", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{SpeciesID: &species})
			return err
		}, true},
		{"種類を自由入力に変えたら評価する", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{SpeciesFreeText: ptr("ガジュマル")})
			return err
		}, true},
		{"名前と購入日だけ変えたら評価しない", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{Name: ptr("モンちゃん"), AcquiredOn: ptr("2026-11-01")})
			return err
		}, false},
		{"アーカイブしたら評価する", func(f plantFixture) error { _, err := f.svc.Archive(t.Context(), f.editor, f.plant); return err }, true},
		{"アーカイブから戻したら評価する", func(f plantFixture) error { _, err := f.svc.Unarchive(t.Context(), f.editor, f.plant); return err }, true},
		{"削除したら評価する", func(f plantFixture) error { return f.svc.Delete(t.Context(), f.editor, f.plant) }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newPlantFixture()
			if err := tt.op(f); err != nil {
				t.Fatal(err)
			}
			var want []householdEvaluation
			if tt.want {
				want = placement(f)
			}
			if !reflect.DeepEqual(f.advice.households, want) {
				t.Errorf("households = %+v, want %+v", f.advice.households, want)
			}
		})
	}

	// 変更が保存されなかったら、助言も変わらないので評価しない
	for _, tt := range []struct {
		name string
		op   func(plantFixture) error
	}{
		{"閲覧者は置き場所を変えられず、評価しない", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.viewer, f.plant, domain.PlantInput{LocationID: &location})
			return err
		}},
		{"置き場所の ID の誤りでは評価しない", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{LocationID: ptr("not-a-uuid")})
			return err
		}},
		{"登録の誤りでは評価しない", func(f plantFixture) error {
			_, err := f.svc.Create(t.Context(), f.editor, f.household, domain.PlantInput{LocationID: &location})
			return err
		}},
		{"閲覧者はアーカイブできず、評価しない", func(f plantFixture) error { _, err := f.svc.Archive(t.Context(), f.viewer, f.plant); return err }},
		{"閲覧者は削除できず、評価しない", func(f plantFixture) error { return f.svc.Delete(t.Context(), f.viewer, f.plant) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newPlantFixture()
			if err := tt.op(f); err == nil {
				t.Fatal("err = nil")
			}
			if len(f.advice.households) != 0 {
				t.Errorf("households = %+v", f.advice.households)
			}
		})
	}

	// 保存先が誤りを返したら（種類が見つからない・同時に削除されたなど）、その誤りを返し、評価しない
	for _, tt := range []struct {
		name string
		op   func(plantFixture) error
	}{
		{"置き場所の変更", func(f plantFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.plant, domain.PlantInput{LocationID: &location})
			return err
		}},
		{"アーカイブ", func(f plantFixture) error { _, err := f.svc.Archive(t.Context(), f.editor, f.plant); return err }},
		{"削除", func(f plantFixture) error { return f.svc.Delete(t.Context(), f.editor, f.plant) }},
	} {
		t.Run(tt.name+"の保存に失敗したら、誤りを返し、評価しない", func(t *testing.T) {
			t.Parallel()
			f := newPlantFixture()
			f.plants.writeErr = errors.New("db down")
			if err := tt.op(f); !errors.Is(err, f.plants.writeErr) {
				t.Fatalf("err = %v, want %v", err, f.plants.writeErr)
			}
			if len(f.advice.households) != 0 {
				t.Errorf("households = %+v", f.advice.households)
			}
		})
	}
}

// TestLocationService_EvaluatesPlacement は、置き場所の室内・屋外が変わったら、世帯の天気の助言と冬の警告を作り直すことを確かめる
// （weather-advice 要件11-5）。置き場所を消すと、植物は置き場所未設定になるので、これも作り直す。
func TestLocationService_EvaluatesPlacement(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		op   func(locationFixture) error
		want bool
	}{
		{"屋外に変えたら評価する", func(f locationFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.location, app.LocationInput{IsIndoor: ptrOf(false)})
			return err
		}, true},
		{"室内に変えたら評価する", func(f locationFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.location, app.LocationInput{IsIndoor: ptrOf(true)})
			return err
		}, true},
		{"名前と窓だけ変えたら評価しない", func(f locationFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.location, app.LocationInput{Name: ptr("寝室"), WindowDirection: ptr("s")})
			return err
		}, false},
		{"置き場所を作っても評価しない（まだ植物がない）", func(f locationFixture) error {
			_, err := f.svc.Create(t.Context(), f.editor, f.household, app.LocationInput{Name: ptr("ベランダ"), IsIndoor: ptrOf(false)})
			return err
		}, false},
		{"削除したら評価する", func(f locationFixture) error { return f.svc.Delete(t.Context(), f.editor, f.location) }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newLocationFixture()
			if err := tt.op(f); err != nil {
				t.Fatal(err)
			}
			var want []householdEvaluation
			if tt.want {
				want = []householdEvaluation{{household: f.household, trigger: advisor.TriggerPlacementChanged}}
			}
			if !reflect.DeepEqual(f.advice.households, want) {
				t.Errorf("households = %+v, want %+v", f.advice.households, want)
			}
		})
	}

	for _, tt := range []struct {
		name string
		op   func(locationFixture) error
	}{
		{"閲覧者は変えられず、評価しない", func(f locationFixture) error {
			_, err := f.svc.Update(t.Context(), f.viewer, f.location, app.LocationInput{IsIndoor: ptrOf(false)})
			return err
		}},
		{"入力の誤りでは評価しない", func(f locationFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.location, app.LocationInput{IsIndoor: ptrOf(false), Shading: ptr("bad")})
			return err
		}},
		{"閲覧者は削除できず、評価しない", func(f locationFixture) error { return f.svc.Delete(t.Context(), f.viewer, f.location) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newLocationFixture()
			if err := tt.op(f); err == nil {
				t.Fatal("err = nil")
			}
			if len(f.advice.households) != 0 {
				t.Errorf("households = %+v", f.advice.households)
			}
		})
	}

	// 保存先が誤りを返したら、その誤りを返し、評価しない
	for _, tt := range []struct {
		name string
		op   func(locationFixture) error
	}{
		{"室内・屋外の変更", func(f locationFixture) error {
			_, err := f.svc.Update(t.Context(), f.editor, f.location, app.LocationInput{IsIndoor: ptrOf(false)})
			return err
		}},
		{"削除", func(f locationFixture) error { return f.svc.Delete(t.Context(), f.editor, f.location) }},
	} {
		t.Run(tt.name+"の保存に失敗したら、誤りを返し、評価しない", func(t *testing.T) {
			t.Parallel()
			f := newLocationFixture()
			f.locations.writeErr = errors.New("db down")
			if err := tt.op(f); !errors.Is(err, f.locations.writeErr) {
				t.Fatalf("err = %v, want %v", err, f.locations.writeErr)
			}
			if len(f.advice.households) != 0 {
				t.Errorf("households = %+v", f.advice.households)
			}
		})
	}
}

package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// fakeSuggestions は、app.SuggestionRepository の偽物である。提案をメモリに持ち、重複防止のキーで重複を防ぐ。
type fakeSuggestions struct {
	subject    advisor.Subject
	byID       map[uuid.UUID]domain.Suggestion
	listedOn   []civil.Date
	acceptedOn []civil.Date
	retracted  []retraction
	// plants は、世帯のアーカイブしていない植物である。subject を植物の ID だけ変えて返す
	plants        []uuid.UUID
	plantsErr     error
	plantsListed  int
	retractedAll  []string // RetractProvider で撤回したプロバイダ
	retractAllErr error
	retractErr    error
	// まとめた助言（weather-advice 要件11）
	savedGroups     []savedGroup
	saveGroupErr    error
	retractedGroups []groupRetraction
	hidden          []hideCall
	hemisphere      domain.Hemisphere // 空なら北半球
}

type savedGroup struct {
	suggestion domain.Suggestion
	plants     []uuid.UUID
}

type groupRetraction struct {
	providerID string
	validFrom  civil.Date
	keep       []string
}

type hideCall struct {
	id, user uuid.UUID
	until    civil.Date
}

func (f *fakeSuggestions) SaveGroup(_ context.Context, s domain.Suggestion, plantIDs []uuid.UUID) (domain.Suggestion, bool, error) {
	if f.saveGroupErr != nil {
		return domain.Suggestion{}, false, f.saveGroupErr
	}
	f.savedGroups = append(f.savedGroups, savedGroup{suggestion: s, plants: plantIDs})
	return s, true, nil
}

func (f *fakeSuggestions) RetractGroups(_ context.Context, householdID uuid.UUID, providerID string, validFrom civil.Date, keep []string) error {
	f.retractedGroups = append(f.retractedGroups, groupRetraction{providerID: providerID, validFrom: validFrom, keep: keep})
	return nil
}

func (f *fakeSuggestions) Scope(_ context.Context, id uuid.UUID) (uuid.UUID, string, error) {
	s, ok := f.byID[id]
	if !ok {
		return uuid.Nil, "", domain.ErrNotFound
	}
	return s.HouseholdID, s.GroupKey, nil
}

func (f *fakeSuggestions) Hide(_ context.Context, householdID, id, userID uuid.UUID, until civil.Date) (domain.Suggestion, error) {
	s := f.byID[id]
	if err := domain.CheckDismiss(s); err != nil {
		return domain.Suggestion{}, err
	}
	f.hidden = append(f.hidden, hideCall{id: id, user: userID, until: until})
	return s, nil
}

type retraction struct {
	providerID string
	taskID     uuid.UUID
	plantID    uuid.UUID
	validFrom  civil.Date
	keep       []string
}

func (f *fakeSuggestions) Subject(_ context.Context, plantID uuid.UUID) (advisor.Subject, error) {
	if plantID == f.subject.Plant.ID {
		return f.subject, nil
	}
	if slices.Contains(f.plants, plantID) {
		sub := f.subject
		sub.Plant.ID = plantID
		return sub, nil
	}
	return advisor.Subject{}, domain.ErrNotFound
}

func (f *fakeSuggestions) RetractForPlant(_ context.Context, householdID uuid.UUID, providerID string, plantID uuid.UUID, validFrom civil.Date, keep []string) error {
	f.retracted = append(f.retracted, retraction{providerID: providerID, plantID: plantID, validFrom: validFrom, keep: keep})
	return f.retractErr
}

func (f *fakeSuggestions) RetractProvider(_ context.Context, householdID uuid.UUID, providerID string) error {
	f.retractedAll = append(f.retractedAll, providerID)
	return f.retractAllErr
}

func (f *fakeSuggestions) ActivePlantIDs(_ context.Context, householdID uuid.UUID) ([]uuid.UUID, error) {
	f.plantsListed++
	return f.plants, f.plantsErr
}

func (f *fakeSuggestions) Save(_ context.Context, s domain.Suggestion) (domain.Suggestion, bool, error) {
	for _, existing := range f.byID {
		if existing.HouseholdID == s.HouseholdID && existing.DedupeKey == s.DedupeKey {
			return domain.Suggestion{}, false, nil
		}
	}
	s.ID = uuid.Must(uuid.NewV7())
	f.byID[s.ID] = s
	return s, true, nil
}

func (f *fakeSuggestions) Retract(_ context.Context, householdID uuid.UUID, providerID string, taskID uuid.UUID, keep []string) error {
	f.retracted = append(f.retracted, retraction{providerID: providerID, taskID: taskID, keep: keep})
	return nil
}

func (f *fakeSuggestions) HouseholdOf(_ context.Context, id uuid.UUID) (uuid.UUID, error) {
	s, ok := f.byID[id]
	if !ok {
		return uuid.Nil, domain.ErrNotFound
	}
	return s.HouseholdID, nil
}

func (f *fakeSuggestions) TimeZoneOf(context.Context, uuid.UUID) (string, error) {
	return "Asia/Tokyo", nil
}

func (f *fakeSuggestions) HemisphereOf(context.Context, uuid.UUID) (domain.Hemisphere, error) {
	return f.hemisphere, nil
}

func (f *fakeSuggestions) ListActive(_ context.Context, householdID uuid.UUID, on civil.Date) ([]domain.Suggestion, error) {
	f.listedOn = append(f.listedOn, on)
	return []domain.Suggestion{}, nil
}

func (f *fakeSuggestions) Accept(_ context.Context, householdID, id, actorID uuid.UUID, in domain.AcceptInput, today civil.Date) (domain.Suggestion, domain.CareTask, error) {
	f.acceptedOn = append(f.acceptedOn, today)
	s := f.byID[id]
	plan, err := domain.PlanAcceptance(s, in, today)
	if err != nil {
		return domain.Suggestion{}, domain.CareTask{}, err
	}
	s.Status, s.RespondedBy = domain.SuggestionAccepted, uuid.NullUUID{UUID: actorID, Valid: true}
	f.byID[id] = s
	var task domain.CareTask
	if plan.Task != nil {
		task = domain.CareTask{ID: uuid.Must(uuid.NewV7()), CareTaskProfile: plan.Task.CareTaskProfile, NextDueOn: plan.Task.NextDueOn}
	}
	return s, task, nil
}

func (f *fakeSuggestions) Dismiss(_ context.Context, householdID, id, actorID uuid.UUID) (domain.Suggestion, error) {
	s := f.byID[id]
	if err := domain.CheckDismiss(s); err != nil {
		return domain.Suggestion{}, err
	}
	s.Status, s.RespondedBy = domain.SuggestionDismissed, uuid.NullUUID{UUID: actorID, Valid: true}
	f.byID[id] = s
	return s, nil
}

// fakeAdvisor は、決まった提案（またはエラー・panic）を返すプロバイダである。受け取った情報を記録する。
type fakeAdvisor struct {
	id        string
	triggers  []advisor.Trigger
	proposals []advisor.Proposal
	err       error
	panics    bool
	got       []advisor.Context
	// propose があれば、proposals・err の代わりに、植物ごとの提案を返す
	propose func(in advisor.Context) ([]advisor.Proposal, error)
}

func (a *fakeAdvisor) ID() string                  { return a.id }
func (a *fakeAdvisor) Triggers() []advisor.Trigger { return a.triggers }
func (a *fakeAdvisor) Advise(_ context.Context, in advisor.Context) ([]advisor.Proposal, error) {
	a.got = append(a.got, in)
	if a.panics {
		panic("boom")
	}
	if a.propose != nil {
		return a.propose(in)
	}
	return a.proposals, a.err
}

func proposal(key string) advisor.Proposal {
	return advisor.Proposal{
		Kind: domain.SuggestionDo, Action: domain.SuggestionCreateTask, TaskKind: domain.CareRepotting,
		TaskSchedule: domain.Schedule{Base: domain.Interval{Value: 12, Unit: domain.IntervalMonth}},
		ProposedDate: civil.Date{Year: 2027, Month: 5, Day: 1}, MessageKey: "m", ReasonKey: "r",
		ValidFrom: civil.Date{Year: 2026, Month: 11, Day: 6}, DedupeKey: key,
	}
}

// suggestionNow は、日本時間の 2026-11-06 0:30（UTC では 11/5）である。
var suggestionNow = time.Date(2026, 11, 5, 15, 30, 0, 0, time.UTC)

type suggestionFixture struct {
	householdFixture
	plant uuid.UUID
	repo  *fakeSuggestions
	logs  *bytes.Buffer
}

func newSuggestionFixture() suggestionFixture {
	hf := newHouseholdFixture()
	f := suggestionFixture{householdFixture: hf, plant: uuid.Must(uuid.NewV7()), logs: &bytes.Buffer{}}
	f.repo = &fakeSuggestions{byID: map[uuid.UUID]domain.Suggestion{}, subject: advisor.Subject{
		Household: domain.Household{ID: hf.household, TimeZone: "Asia/Tokyo"},
		Plant:     domain.Plant{ID: f.plant, HouseholdID: hf.household},
	}}
	return f
}

func (f suggestionFixture) service(advisors ...advisor.Advisor) *app.SuggestionService {
	r, err := advisor.NewRegistry(advisors...)
	if err != nil {
		panic(err)
	}
	return app.NewSuggestionService(f.repo, r, f.authz, func() time.Time { return suggestionNow }, slog.New(slog.NewTextHandler(f.logs, nil)))
}

// addSuggestion は、未回答の提案を1件入れる。
func (f suggestionFixture) addSuggestion(action domain.SuggestionAction) uuid.UUID {
	s := domain.Suggestion{
		ID: uuid.Must(uuid.NewV7()), HouseholdID: f.household, PlantID: f.plant, Kind: domain.SuggestionDo, Action: action,
		TaskKind: domain.CareRepotting, TaskSchedule: domain.Schedule{Base: domain.Interval{Value: 12, Unit: domain.IntervalMonth}},
		ProposedDate: civil.Date{Year: 2027, Month: 5, Day: 1}, ValidFrom: civil.Date{Year: 2026, Month: 11, Day: 1}, Status: domain.SuggestionPending,
	}
	f.repo.byID[s.ID] = s
	return s.ID
}

func TestSuggestionService_Evaluate(t *testing.T) {
	t.Parallel()

	t.Run("きっかけのプロバイダを呼び、返した提案を提案元つきで保存する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		created := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}, proposals: []advisor.Proposal{proposal("k1")}}
		daily := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, proposals: []advisor.Proposal{proposal("k2")}}
		got := f.service(created, daily).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: f.plant})

		if len(got) != 1 || got[0].ProviderID != "repotting.v1" || got[0].HouseholdID != f.household || got[0].PlantID != f.plant || got[0].DedupeKey != "k1" {
			t.Fatalf("suggestions = %+v", got)
		}
		if len(daily.got) != 0 {
			t.Errorf("daily advisor was called")
		}
		// 今日は、世帯のタイムゾーンで決める
		if in := created.got[0]; in.Trigger != advisor.TriggerPlantCreated || in.Today != (civil.Date{Year: 2026, Month: 11, Day: 6}) || in.Plant.ID != f.plant {
			t.Errorf("context = %+v", in)
		}
	})

	t.Run("同じ提案は二度作らない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		svc := f.service(&fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}, proposals: []advisor.Proposal{proposal("k1")}})
		ev := app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: f.plant}
		svc.Evaluate(t.Context(), ev)
		if got := svc.Evaluate(t.Context(), ev); len(got) != 0 || len(f.repo.byID) != 1 {
			t.Errorf("second = %+v, stored = %d", got, len(f.repo.byID))
		}
	})

	t.Run("失敗したプロバイダは記録して飛ばし、ほかのプロバイダの提案は保存する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		trig := []advisor.Trigger{advisor.TriggerPlantCreated}
		// エラーを返したプロバイダの提案は、一緒に返されても保存しない（途中までの結果かもしれないため）
		failing := &fakeAdvisor{id: "fail.v1", triggers: trig, proposals: []advisor.Proposal{proposal("partial")}, err: errors.New("species lookup failed")}
		panicking := &fakeAdvisor{id: "panic.v1", triggers: trig, panics: true}
		broken := proposal("broken")
		broken.MessageKey = ""
		invalid := &fakeAdvisor{id: "invalid.v1", triggers: trig, proposals: []advisor.Proposal{broken, proposal("ok2")}}
		ok := &fakeAdvisor{id: "ok.v1", triggers: trig, proposals: []advisor.Proposal{proposal("ok1")}}

		got := f.service(failing, panicking, invalid, ok).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: f.plant})
		var keys []string
		for _, s := range got {
			keys = append(keys, s.DedupeKey)
		}
		if !slices.Equal(keys, []string{"ok2", "ok1"}) {
			t.Errorf("keys = %v", keys)
		}
		for _, id := range []string{"fail.v1", "panic.v1", "invalid.v1"} {
			if !strings.Contains(f.logs.String(), id) {
				t.Errorf("log does not mention %s:\n%s", id, f.logs.String())
			}
		}
	})

	t.Run("アーカイブした植物には、プロバイダを呼ばない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		archivedAt := suggestionNow
		f.repo.subject.Plant.ArchivedAt = &archivedAt
		a := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}, proposals: []advisor.Proposal{proposal("k1")}}
		if got := f.service(a).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: f.plant}); len(got) != 0 || len(a.got) != 0 {
			t.Errorf("suggestions = %+v, calls = %d", got, len(a.got))
		}
	})

	t.Run("植物がなくても、エラーにせず記録だけする", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		got := f.service().Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: uuid.Must(uuid.NewV7())})
		if len(got) != 0 || f.logs.Len() == 0 {
			t.Errorf("suggestions = %+v, logs = %q", got, f.logs.String())
		}
	})

	t.Run("予定日の変更では、プロバイダが今回返さなかった、そのタスクへの前の提案を撤回する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		task := uuid.Must(uuid.NewV7())
		trig := []advisor.Trigger{advisor.TriggerTaskDueChanged}
		ok := &fakeAdvisor{id: "repotting.v1", triggers: trig, proposals: []advisor.Proposal{proposal("k1")}}
		failing := &fakeAdvisor{id: "fail.v1", triggers: trig, err: errors.New("boom")}
		f.service(ok, failing).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerTaskDueChanged, PlantID: f.plant, TaskID: task})
		// 失敗したプロバイダの前の提案は、今の考えがわからないので撤回しない
		want := []retraction{{providerID: "repotting.v1", taskID: task, keep: []string{"k1"}}}
		if !reflect.DeepEqual(f.repo.retracted, want) {
			t.Errorf("retracted = %+v, want %+v", f.repo.retracted, want)
		}
	})

	t.Run("植物への評価では、撤回しない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		a := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}}
		f.service(a).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: f.plant})
		if len(f.repo.retracted) != 0 {
			t.Errorf("retracted = %+v", f.repo.retracted)
		}
	})

	// 置き場所の変化でも、室内に戻した植物への今日の天気の助言（雨の日の水やりの見送りなど）を残さない
	for _, trigger := range []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerWeatherUpdated, advisor.TriggerPlacementChanged} {
		t.Run(string(trigger)+"では、プロバイダが今回返さなかった、その植物への今日の提案を撤回する", func(t *testing.T) {
			t.Parallel()
			f := newSuggestionFixture()
			trig := []advisor.Trigger{trigger}
			ok := &fakeAdvisor{id: "weather.v1", triggers: trig, proposals: []advisor.Proposal{proposal("k1")}}
			none := &fakeAdvisor{id: "other.v1", triggers: trig}
			failing := &fakeAdvisor{id: "fail.v1", triggers: trig, err: errors.New("boom")}
			f.service(ok, none, failing).Evaluate(t.Context(), app.AdviceEvent{Trigger: trigger, PlantID: f.plant})
			// 今日は世帯のタイムゾーンで決める。失敗したプロバイダの提案は撤回しない
			today := civil.Date{Year: 2026, Month: 11, Day: 6}
			want := []retraction{
				{providerID: "weather.v1", plantID: f.plant, validFrom: today, keep: []string{"k1"}},
				{providerID: "other.v1", plantID: f.plant, validFrom: today, keep: []string{}},
			}
			if !reflect.DeepEqual(f.repo.retracted, want) {
				t.Errorf("retracted = %+v, want %+v", f.repo.retracted, want)
			}
		})
	}

	t.Run("今日の提案の撤回に失敗しても、記録して続ける", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.retractErr = errors.New("db down")
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, proposals: []advisor.Proposal{proposal("k1")}}
		got := f.service(a).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerDaily, PlantID: f.plant})
		if len(got) != 1 || !strings.Contains(f.logs.String(), "db down") {
			t.Errorf("suggestions = %+v, logs = %q", got, f.logs.String())
		}
	})

	t.Run("プロバイダに世帯の地点の予報を渡す", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		forecast := &domain.Forecast{Point: domain.GridPoint{Lat: 35.7, Lon: 139.7}}
		f.repo.subject.Forecast = forecast
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerWeatherUpdated}}
		f.service(a).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerWeatherUpdated, PlantID: f.plant})
		if len(a.got) != 1 || a.got[0].Forecast != forecast {
			t.Errorf("context = %+v", a.got)
		}
	})

	t.Run("予定日の変更では、対象のタスクを渡す", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		a := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerTaskDueChanged}}
		task := uuid.Must(uuid.NewV7())
		f.service(a).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerTaskDueChanged, PlantID: f.plant, TaskID: task})
		if len(a.got) != 1 || a.got[0].TaskID != task {
			t.Errorf("context = %+v", a.got)
		}
	})
}

func TestSuggestionService_EvaluateHousehold(t *testing.T) {
	t.Parallel()

	t.Run("世帯の植物を、きっかけで1つずつ評価する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		p1, p2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		f.repo.plants = []uuid.UUID{p1, p2}
		weather := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerWeatherUpdated}}
		repotting := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}}
		f.service(weather, repotting).EvaluateHousehold(t.Context(), f.household, advisor.TriggerWeatherUpdated)

		var plants []uuid.UUID
		for _, in := range weather.got {
			if in.Trigger != advisor.TriggerWeatherUpdated {
				t.Errorf("trigger = %q", in.Trigger)
			}
			plants = append(plants, in.Plant.ID)
		}
		if !slices.Equal(plants, []uuid.UUID{p1, p2}) || len(repotting.got) != 0 {
			t.Errorf("evaluated plants = %v, repotting calls = %d", plants, len(repotting.got))
		}
	})

	t.Run("きっかけのプロバイダがなければ、植物を読まない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.plants = []uuid.UUID{uuid.Must(uuid.NewV7())}
		f.service(&fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}}).
			EvaluateHousehold(t.Context(), f.household, advisor.TriggerWeatherUpdated)
		if f.repo.plantsListed != 0 {
			t.Errorf("plants listed %d times", f.repo.plantsListed)
		}
	})

	t.Run("植物を読めなければ、記録だけする", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.plantsErr = errors.New("db down")
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerWeatherUpdated}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerWeatherUpdated)
		if len(a.got) != 0 || !strings.Contains(f.logs.String(), "db down") {
			t.Errorf("calls = %d, logs = %q", len(a.got), f.logs.String())
		}
	})
}

func TestSuggestionService_RetractWeatherAdvice(t *testing.T) {
	t.Parallel()

	t.Run("天気の更新をきっかけに持つプロバイダの提案だけを撤回する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		weather := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerWeatherUpdated}}
		daily := &fakeAdvisor{id: "daily.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}}
		repotting := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}}
		f.service(repotting, daily, weather).RetractWeatherAdvice(t.Context(), f.household)
		if !slices.Equal(f.repo.retractedAll, []string{"weather.v1"}) {
			t.Errorf("retracted providers = %v", f.repo.retractedAll)
		}
	})

	t.Run("撤回に失敗しても、記録だけする", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.retractAllErr = errors.New("db down")
		f.service(&fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerWeatherUpdated}}).RetractWeatherAdvice(t.Context(), f.household)
		if !strings.Contains(f.logs.String(), "db down") {
			t.Errorf("logs = %q", f.logs.String())
		}
	})
}

func TestSuggestionService_List(t *testing.T) {
	t.Parallel()

	t.Run("閲覧者も見られ、日付を省くと世帯のタイムゾーンでの今日にする", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		if _, err := f.service().List(t.Context(), f.viewer, f.household, nil); err != nil {
			t.Fatal(err)
		}
		if f.repo.listedOn[0] != (civil.Date{Year: 2026, Month: 11, Day: 6}) {
			t.Errorf("on = %v", f.repo.listedOn)
		}
	})

	t.Run("アプリが送った日付で絞る", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		if _, err := f.service().List(t.Context(), f.viewer, f.household, ptr("2026-11-10")); err != nil {
			t.Fatal(err)
		}
		if f.repo.listedOn[0] != (civil.Date{Year: 2026, Month: 11, Day: 10}) {
			t.Errorf("on = %v", f.repo.listedOn)
		}
	})

	t.Run("メンバーでない人には、入力の誤りより先に 404 を返す", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		if _, err := f.service().List(t.Context(), f.stranger, f.household, ptr("x")); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestSuggestionService_Accept(t *testing.T) {
	t.Parallel()

	t.Run("編集者が採用すると、提案日を予定日にしたタスクを作り、対応した人を記録する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addSuggestion(domain.SuggestionCreateTask)
		s, task, err := f.service().Accept(t.Context(), f.editor, id, domain.AcceptInput{})
		if err != nil {
			t.Fatal(err)
		}
		if s.Status != domain.SuggestionAccepted || s.RespondedBy.UUID != f.editor || task.Kind != domain.CareRepotting || task.NextDueOn != (civil.Date{Year: 2027, Month: 5, Day: 1}) {
			t.Errorf("suggestion = %+v, task = %+v", s, task)
		}
		if f.repo.acceptedOn[0] != (civil.Date{Year: 2026, Month: 11, Day: 6}) {
			t.Errorf("today = %v", f.repo.acceptedOn)
		}
	})

	t.Run("採用でタスクを作ったら、そのタスクで予定日の提案を評価する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addSuggestion(domain.SuggestionCreateTask)
		a := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerTaskDueChanged}}
		_, task, err := f.service(a).Accept(t.Context(), f.editor, id, domain.AcceptInput{Date: ptr("2027-07-20")})
		if err != nil {
			t.Fatal(err)
		}
		if len(a.got) != 1 || a.got[0].TaskID != task.ID || a.got[0].Plant.ID != f.plant {
			t.Errorf("contexts = %+v", a.got)
		}
	})

	t.Run("タスクを作らない提案の採用では、評価しない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addSuggestion(domain.SuggestionInfo)
		a := &fakeAdvisor{id: "repotting.v1", triggers: []advisor.Trigger{advisor.TriggerTaskDueChanged}}
		if _, _, err := f.service(a).Accept(t.Context(), f.editor, id, domain.AcceptInput{}); err != nil {
			t.Fatal(err)
		}
		if len(a.got) != 0 {
			t.Errorf("contexts = %+v", a.got)
		}
	})

	t.Run("閲覧者は採用できない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addSuggestion(domain.SuggestionCreateTask)
		if _, _, err := f.service().Accept(t.Context(), f.viewer, id, domain.AcceptInput{}); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("err = %v, want ErrForbidden", err)
		}
	})

	t.Run("提案がなければ 404", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		if _, _, err := f.service().Accept(t.Context(), f.owner, uuid.Must(uuid.NewV7()), domain.AcceptInput{}); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}

func TestSuggestionService_Dismiss(t *testing.T) {
	t.Parallel()

	t.Run("見送ると、対応した人を記録する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addSuggestion(domain.SuggestionCreateTask)
		s, err := f.service().Dismiss(t.Context(), f.editor, id, domain.DismissInput{})
		if err != nil || s.Status != domain.SuggestionDismissed || s.RespondedBy.UUID != f.editor {
			t.Errorf("suggestion = %+v, %v", s, err)
		}
	})

	t.Run("閲覧者は見送れない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addSuggestion(domain.SuggestionCreateTask)
		if _, err := f.service().Dismiss(t.Context(), f.viewer, id, domain.DismissInput{}); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("err = %v, want ErrForbidden", err)
		}
	})
}

// groupedProposal は、今日（2026-11-06）の、まとめた助言の提案である（weather-advice 要件11-1）。
func groupedProposal(groupKey string) advisor.Proposal {
	today := civil.Date{Year: 2026, Month: 11, Day: 6}
	return advisor.Proposal{
		Kind: domain.SuggestionDo, Action: domain.SuggestionInfo, MessageKey: "m", ReasonKey: "r",
		ReasonParams: map[string]any{"tempMax": 36.0}, ValidFrom: today, ValidUntil: today, GroupKey: groupKey,
	}
}

func TestSuggestionService_EvaluateHousehold_Groups(t *testing.T) {
	t.Parallel()
	today := civil.Date{Year: 2026, Month: 11, Day: 6}

	t.Run("あてはまった植物を、規則ごとに世帯に1件にまとめて保存し、ほかのまとめた助言を撤回する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		p1, p2, p3 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		f.repo.plants = []uuid.UUID{p1, p2, p3}
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, propose: func(in advisor.Context) ([]advisor.Proposal, error) {
			switch in.Plant.ID {
			case p1:
				return []advisor.Proposal{groupedProposal("weather:heat_outdoor"), groupedProposal("weather:wind_outdoor")}, nil
			case p2:
				return []advisor.Proposal{groupedProposal("weather:heat_outdoor")}, nil
			}
			return nil, nil
		}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerDaily)

		if len(f.repo.savedGroups) != 2 {
			t.Fatalf("saved groups = %+v", f.repo.savedGroups)
		}
		heat, wind := f.repo.savedGroups[0], f.repo.savedGroups[1]
		if heat.suggestion.GroupKey != "weather:heat_outdoor" || !slices.Equal(heat.plants, []uuid.UUID{p1, p2}) ||
			wind.suggestion.GroupKey != "weather:wind_outdoor" || !slices.Equal(wind.plants, []uuid.UUID{p1}) {
			t.Errorf("heat = %+v, wind = %+v", heat, wind)
		}
		if s := heat.suggestion; s.HouseholdID != f.household || s.ProviderID != "weather.v1" || s.PlantID != uuid.Nil ||
			s.DedupeKey != "weather:heat_outdoor:2026-11-06" || string(s.ReasonParams) != `{"tempMax":36}` {
			t.Errorf("heat suggestion = %+v", s)
		}
		want := []groupRetraction{{providerID: "weather.v1", validFrom: today, keep: []string{"weather:heat_outdoor:2026-11-06", "weather:wind_outdoor:2026-11-06"}}}
		if !reflect.DeepEqual(f.repo.retractedGroups, want) {
			t.Errorf("retracted groups = %+v, want %+v", f.repo.retractedGroups, want)
		}
		if len(f.repo.byID) != 0 {
			t.Errorf("grouped proposals were saved per plant: %+v", f.repo.byID)
		}
	})

	t.Run("あてはまる植物がなければ、保存せず、その日のまとめた助言をすべて撤回する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.plants = []uuid.UUID{uuid.Must(uuid.NewV7())}
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerDaily)
		if len(f.repo.savedGroups) != 0 || len(f.repo.retractedGroups) != 1 || len(f.repo.retractedGroups[0].keep) != 0 ||
			f.repo.retractedGroups[0].validFrom != today {
			t.Errorf("saved = %+v, retracted = %+v", f.repo.savedGroups, f.repo.retractedGroups)
		}
	})

	t.Run("プロバイダが1つの植物で失敗したら、まとめた助言を保存も撤回もしない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		p1, p2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		f.repo.plants = []uuid.UUID{p1, p2}
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, propose: func(in advisor.Context) ([]advisor.Proposal, error) {
			if in.Plant.ID == p2 {
				return nil, errors.New("advisor broke")
			}
			return []advisor.Proposal{groupedProposal("weather:heat_outdoor")}, nil
		}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerDaily)
		// 一部の植物だけでまとめると、失敗した植物が対象から外れてしまうため、前の1件をそのまま残す
		if len(f.repo.savedGroups) != 0 || len(f.repo.retractedGroups) != 0 || !strings.Contains(f.logs.String(), "advisor broke") {
			t.Errorf("saved = %+v, retracted = %+v, logs = %q", f.repo.savedGroups, f.repo.retractedGroups, f.logs.String())
		}
	})

	t.Run("保存に失敗したまとめた助言は、撤回しない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.plants = []uuid.UUID{uuid.Must(uuid.NewV7())}
		f.repo.saveGroupErr = errors.New("db down")
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, proposals: []advisor.Proposal{groupedProposal("weather:heat_outdoor")}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerDaily)
		if len(f.repo.retractedGroups) != 1 || !slices.Equal(f.repo.retractedGroups[0].keep, []string{"weather:heat_outdoor:2026-11-06"}) ||
			!strings.Contains(f.logs.String(), "db down") {
			t.Errorf("retracted = %+v, logs = %q", f.repo.retractedGroups, f.logs.String())
		}
	})

	t.Run("検証を通らないまとめた提案は、保存せず記録する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		f.repo.plants = []uuid.UUID{uuid.Must(uuid.NewV7())}
		bad := groupedProposal("weather:heat_outdoor")
		bad.Action = domain.SuggestionSkipToday // まとめた助言は情報だけ
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, proposals: []advisor.Proposal{bad}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerDaily)
		if len(f.repo.savedGroups) != 0 || !strings.Contains(f.logs.String(), "invalid grouped proposal") {
			t.Errorf("saved = %+v, logs = %q", f.repo.savedGroups, f.logs.String())
		}
	})

	t.Run("まとめない提案は、これまでどおり植物ごとに保存する", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		p1, p2 := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
		f.repo.plants = []uuid.UUID{p1, p2}
		a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}, propose: func(in advisor.Context) ([]advisor.Proposal, error) {
			return []advisor.Proposal{proposal("plain:" + in.Plant.ID.String())}, nil
		}}
		f.service(a).EvaluateHousehold(t.Context(), f.household, advisor.TriggerDaily)
		if len(f.repo.byID) != 2 || len(f.repo.savedGroups) != 0 {
			t.Errorf("per plant = %d, groups = %+v", len(f.repo.byID), f.repo.savedGroups)
		}
	})
}

// まとめた提案は、世帯の評価でしか作れない（1つの植物の評価では、ほかの植物があてはまるかわからないため）。
func TestSuggestionService_Evaluate_IgnoresGroups(t *testing.T) {
	t.Parallel()
	f := newSuggestionFixture()
	a := &fakeAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}, proposals: []advisor.Proposal{groupedProposal("weather:heat_outdoor")}}
	created := f.service(a).Evaluate(t.Context(), app.AdviceEvent{Trigger: advisor.TriggerPlantCreated, PlantID: f.plant})
	if len(created) != 0 || len(f.repo.byID) != 0 || len(f.repo.savedGroups) != 0 || !strings.Contains(f.logs.String(), "grouped proposal") {
		t.Errorf("created = %+v, groups = %+v, logs = %q", created, f.repo.savedGroups, f.logs.String())
	}
}

// addGroup は、未回答のまとめた助言を1件入れる。
func (f suggestionFixture) addGroup() uuid.UUID {
	today := civil.Date{Year: 2026, Month: 11, Day: 6}
	s := domain.Suggestion{
		ID: uuid.Must(uuid.NewV7()), HouseholdID: f.household, Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		ValidFrom: today, ValidUntil: today, GroupKey: "weather:heat_outdoor", DedupeKey: "weather:heat_outdoor:2026-11-06", Status: domain.SuggestionPending,
	}
	f.repo.byID[s.ID] = s
	return s.ID
}

// addGroupAs は、on の日に有効な、未回答のまとめた助言を1件入れる。
func (f suggestionFixture) addGroupAs(groupKey string, on civil.Date) uuid.UUID {
	s := domain.Suggestion{
		ID: uuid.Must(uuid.NewV7()), HouseholdID: f.household, Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		ValidFrom: on, ValidUntil: on, GroupKey: groupKey, DedupeKey: advisor.GroupDedupeKey(groupKey, on), Status: domain.SuggestionPending,
	}
	f.repo.byID[s.ID] = s
	return s.ID
}

// serviceAt は、now を今の時刻とするサービスである。
func (f suggestionFixture) serviceAt(now time.Time) *app.SuggestionService {
	r, err := advisor.NewRegistry()
	if err != nil {
		panic(err)
	}
	return app.NewSuggestionService(f.repo, r, f.authz, func() time.Time { return now }, slog.New(slog.NewTextHandler(f.logs, nil)))
}

func TestSuggestionService_Dismiss_Group(t *testing.T) {
	t.Parallel()

	t.Run("まとめた助言の見送りは、見送ったメンバーの今日までの非表示にする（閲覧者もできる）", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addGroup()
		s, err := f.service().Dismiss(t.Context(), f.viewer, id, domain.DismissInput{})
		if err != nil || s.Status != domain.SuggestionPending {
			t.Fatalf("suggestion = %+v, err = %v", s, err)
		}
		want := []hideCall{{id: id, user: f.viewer, until: civil.Date{Year: 2026, Month: 11, Day: 6}}}
		if !reflect.DeepEqual(f.repo.hidden, want) || f.repo.byID[id].Status != domain.SuggestionPending {
			t.Errorf("hidden = %+v, status = %s", f.repo.hidden, f.repo.byID[id].Status)
		}
	})

	t.Run("世帯のメンバーでなければ、見送れない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addGroup()
		if _, err := f.service().Dismiss(t.Context(), f.stranger, id, domain.DismissInput{}); !errors.Is(err, domain.ErrForbidden) && !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrForbidden or ErrNotFound", err)
		}
		if len(f.repo.hidden) != 0 {
			t.Errorf("hidden = %+v", f.repo.hidden)
		}
	})

	t.Run("冬の警告で「この冬は再表示しない」を選べば、その冬の最後の日まで非表示にする", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name       string
			hemisphere domain.Hemisphere
			now        time.Time
			until      civil.Date
		}{
			{"北半球の12月は、次の年の2月末日まで", domain.HemisphereNorth, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), civil.Date{Year: 2027, Month: 2, Day: 28}},
			{"北半球の1月は、その年の2月末日まで", "", time.Date(2028, 1, 10, 0, 0, 0, 0, time.UTC), civil.Date{Year: 2028, Month: 2, Day: 29}},
			{"南半球は8月31日まで", domain.HemisphereSouth, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), civil.Date{Year: 2026, Month: 8, Day: 31}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := newSuggestionFixture()
				f.repo.hemisphere = tc.hemisphere
				today := domain.TodayIn(tc.now, "Asia/Tokyo")
				id := f.addGroupAs(domain.GroupWinterIndoor, today)
				if _, err := f.serviceAt(tc.now).Dismiss(t.Context(), f.viewer, id, domain.DismissInput{MuteThisSeason: true}); err != nil {
					t.Fatal(err)
				}
				if want := []hideCall{{id: id, user: f.viewer, until: tc.until}}; !reflect.DeepEqual(f.repo.hidden, want) {
					t.Errorf("hidden = %+v, want %+v", f.repo.hidden, want)
				}
			})
		}
	})

	t.Run("冬の期間でない日に選ばれたら、今日までにとどめる", func(t *testing.T) {
		t.Parallel()
		// 冬の警告は冬の期間にだけ作り、日をまたいだ見送りは有効期間切れで断るので、ふつうは起きない。備えとして今日までにとどめる
		f := newSuggestionFixture()
		now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
		id := f.addGroupAs(domain.GroupWinterIndoor, civil.Date{Year: 2027, Month: 3, Day: 1})
		if _, err := f.serviceAt(now).Dismiss(t.Context(), f.viewer, id, domain.DismissInput{MuteThisSeason: true}); err != nil {
			t.Fatal(err)
		}
		if want := []hideCall{{id: id, user: f.viewer, until: civil.Date{Year: 2027, Month: 3, Day: 1}}}; !reflect.DeepEqual(f.repo.hidden, want) {
			t.Errorf("hidden = %+v, want until today", f.repo.hidden)
		}
	})

	t.Run("冬の警告でも、選ばなければ今日までの非表示にする", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		now := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
		id := f.addGroupAs(domain.GroupWinterIndoor, civil.Date{Year: 2026, Month: 12, Day: 24})
		if _, err := f.serviceAt(now).Dismiss(t.Context(), f.viewer, id, domain.DismissInput{}); err != nil {
			t.Fatal(err)
		}
		if want := []hideCall{{id: id, user: f.viewer, until: civil.Date{Year: 2026, Month: 12, Day: 24}}}; !reflect.DeepEqual(f.repo.hidden, want) {
			t.Errorf("hidden = %+v", f.repo.hidden)
		}
	})

	t.Run("冬の警告でない提案に「この冬は再表示しない」を送ると、入力の誤り", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		grouped, plain := f.addGroup(), f.addSuggestion(domain.SuggestionCreateTask)
		for _, c := range []struct {
			id   uuid.UUID
			user uuid.UUID
		}{{grouped, f.viewer}, {plain, f.editor}} {
			_, err := f.service().Dismiss(t.Context(), c.user, c.id, domain.DismissInput{MuteThisSeason: true})
			var v *domain.ValidationError
			if !errors.As(err, &v) || v.Fields["muteThisSeason"] != "invalid" {
				t.Errorf("err = %v, want fields.muteThisSeason = invalid", err)
			}
		}
		if len(f.repo.hidden) != 0 || f.repo.byID[plain].Status != domain.SuggestionPending {
			t.Errorf("hidden = %+v, plain = %s", f.repo.hidden, f.repo.byID[plain].Status)
		}
	})

	t.Run("権限の判定は、入力の検証より先に行う", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		plain := f.addSuggestion(domain.SuggestionCreateTask)
		// 閲覧者は、まとめない提案を見送れないので、入力の誤りより先に権限の誤りを返す
		if _, err := f.service().Dismiss(t.Context(), f.viewer, plain, domain.DismissInput{MuteThisSeason: true}); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("err = %v, want ErrForbidden", err)
		}
	})

	t.Run("まとめた助言は採用できない", func(t *testing.T) {
		t.Parallel()
		f := newSuggestionFixture()
		id := f.addGroup()
		_, _, err := f.service().Accept(t.Context(), f.editor, id, domain.AcceptInput{})
		var conflict *domain.ConflictError
		if !errors.As(err, &conflict) || conflict.Code != domain.ConflictNotAcceptable {
			t.Errorf("err = %v, want not_acceptable", err)
		}
	})
}

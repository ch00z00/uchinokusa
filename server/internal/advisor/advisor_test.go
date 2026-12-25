package advisor_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// stubAdvisor は、決まった提案を返すプロバイダである。
type stubAdvisor struct {
	id       string
	triggers []advisor.Trigger
}

func (a stubAdvisor) ID() string                  { return a.id }
func (a stubAdvisor) Triggers() []advisor.Trigger { return a.triggers }
func (a stubAdvisor) Advise(context.Context, advisor.Context) ([]advisor.Proposal, error) {
	return nil, nil
}

func TestNewRegistry(t *testing.T) {
	t.Parallel()

	t.Run("きっかけごとに、登録した順にプロバイダを返す", func(t *testing.T) {
		t.Parallel()
		a := stubAdvisor{id: "a.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated, advisor.TriggerTaskDueChanged}}
		b := stubAdvisor{id: "b.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}}
		c := stubAdvisor{id: "c.v1", triggers: []advisor.Trigger{advisor.TriggerPlantCreated}}
		r, err := advisor.NewRegistry(a, b, c)
		if err != nil {
			t.Fatal(err)
		}
		ids := func(list []advisor.Advisor) []string {
			out := []string{}
			for _, x := range list {
				out = append(out, x.ID())
			}
			return out
		}
		if got := ids(r.For(advisor.TriggerPlantCreated)); !slices.Equal(got, []string{"a.v1", "c.v1"}) {
			t.Errorf("plant_created = %v", got)
		}
		if got := ids(r.For(advisor.TriggerDaily)); !slices.Equal(got, []string{"b.v1"}) {
			t.Errorf("daily = %v", got)
		}
	})

	t.Run("同じ ID のプロバイダは登録できない", func(t *testing.T) {
		t.Parallel()
		a := stubAdvisor{id: "a.v1"}
		if _, err := advisor.NewRegistry(a, a); err == nil {
			t.Error("err = nil")
		}
	})

	t.Run("空の ID は登録できない", func(t *testing.T) {
		t.Parallel()
		if _, err := advisor.NewRegistry(stubAdvisor{}); err == nil {
			t.Error("err = nil")
		}
	})
}

func validProposal() advisor.Proposal {
	return advisor.Proposal{
		Kind:         domain.SuggestionDo,
		Action:       domain.SuggestionCreateTask,
		TaskKind:     domain.CareRepotting,
		TaskSchedule: domain.Schedule{Base: domain.Interval{Value: 12, Unit: domain.IntervalMonth}},
		ProposedDate: civil.Date{Year: 2027, Month: 5, Day: 1},
		MessageKey:   "repotting.initial",
		ReasonKey:    "repotting.initial.reason",
		ReasonParams: map[string]any{"species": "モンステラ"},
		ValidFrom:    civil.Date{Year: 2026, Month: 11, Day: 6},
		DedupeKey:    "repotting:initial:p1",
	}
}

// groupedProposal は、まとめた助言の正しい提案である（weather-advice 要件11-1）。
func groupedProposal() advisor.Proposal {
	today := civil.Date{Year: 2026, Month: 11, Day: 6}
	return advisor.Proposal{
		Kind:         domain.SuggestionDo,
		Action:       domain.SuggestionInfo,
		MessageKey:   "weather.heat_outdoor",
		ReasonKey:    "weather.heat_outdoor.reason",
		ReasonParams: map[string]any{"tempMax": 36.0, "threshold": 35.0},
		ValidFrom:    today,
		ValidUntil:   today,
		GroupKey:     "weather:heat_outdoor",
	}
}

func TestProposal_Validate(t *testing.T) {
	t.Parallel()
	if err := validProposal().Validate(); err != nil {
		t.Errorf("valid: err = %v", err)
	}

	for _, tt := range []struct {
		name   string
		modify func(*advisor.Proposal)
		want   string
	}{
		{"知らない種類", func(p *advisor.Proposal) { p.Kind = "maybe" }, "kind"},
		{"知らない行動", func(p *advisor.Proposal) { p.Action = "call" }, "action"},
		{"本文のキーがない", func(p *advisor.Proposal) { p.MessageKey = "" }, "message"},
		{"理由のキーがない", func(p *advisor.Proposal) { p.ReasonKey = "" }, "reason"},
		{"重複防止のキーがない", func(p *advisor.Proposal) { p.DedupeKey = "" }, "dedupe"},
		{"有効期間の始まりがない", func(p *advisor.Proposal) { p.ValidFrom = civil.Date{} }, "valid"},
		{"有効期間が逆", func(p *advisor.Proposal) { p.ValidUntil = civil.Date{Year: 2026, Month: 11, Day: 5} }, "valid"},
		{"タスクを作る提案に、作業の種類がない", func(p *advisor.Proposal) { p.TaskKind = "" }, "task"},
		{"タスクを作る提案に、周期がない", func(p *advisor.Proposal) { p.TaskSchedule = domain.Schedule{} }, "task"},
		{"条件つきの提案に、条件がない", func(p *advisor.Proposal) { p.Kind, p.Action = domain.SuggestionConditional, domain.SuggestionInfo }, "condition"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := validProposal()
			tt.modify(&p)
			if err := p.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}

	// まとめた助言：重複防止のキーは保存のときに「まとめの鍵:日付」で作るので、プロバイダは入れない。
	// 今日だけ有効な、タスクに結びつかない情報の提案に限る（世帯で1件にまとめ、メンバーごとに見送るため）
	if err := groupedProposal().Validate(); err != nil {
		t.Errorf("valid grouped: err = %v", err)
	}
	for _, tt := range []struct {
		name   string
		modify func(*advisor.Proposal)
		want   string
	}{
		{"まとめた助言に、重複防止のキーがある", func(p *advisor.Proposal) { p.DedupeKey = "weather:heat_outdoor:p1" }, "dedupe"},
		{"まとめた助言が、タスクを作る", func(p *advisor.Proposal) {
			p.Action, p.TaskKind, p.TaskSchedule = domain.SuggestionCreateTask, domain.CareRepotting, domain.Schedule{Base: domain.Interval{Value: 1, Unit: domain.IntervalMonth}}
		}, "group"},
		{"まとめた助言が、タスクに結びつく", func(p *advisor.Proposal) { p.TargetTaskID = uuid.Must(uuid.NewV7()) }, "group"},
		{"まとめた助言が、今日だけでない", func(p *advisor.Proposal) { p.ValidUntil = civil.Date{Year: 2026, Month: 11, Day: 7} }, "group"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := groupedProposal()
			tt.modify(&p)
			if err := p.Validate(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestProposal_Suggestion_Grouped(t *testing.T) {
	t.Parallel()
	household, plant := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	got, err := groupedProposal().Suggestion("weather.v1", household, plant)
	if err != nil {
		t.Fatal(err)
	}
	// 植物は持たず（対象の植物は別に持つ）、重複防止のキーは「まとめの鍵:日付」にする
	if got.PlantID != uuid.Nil || got.GroupKey != "weather:heat_outdoor" || got.DedupeKey != "weather:heat_outdoor:2026-11-06" {
		t.Errorf("plant = %s, group = %q, dedupe = %q", got.PlantID, got.GroupKey, got.DedupeKey)
	}
}

func TestProposal_Suggestion(t *testing.T) {
	t.Parallel()
	household, plant, task := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	p := validProposal()
	p.TargetTaskID = task

	got, err := p.Suggestion("repotting.v1", household, plant)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Suggestion{
		HouseholdID: household, PlantID: plant, TaskID: task, ProviderID: "repotting.v1",
		Kind: p.Kind, Action: p.Action, TaskKind: p.TaskKind, TaskSchedule: p.TaskSchedule, ProposedDate: p.ProposedDate,
		MessageKey: p.MessageKey, MessageParams: json.RawMessage(`{}`), ReasonKey: p.ReasonKey, ReasonParams: json.RawMessage(`{"species":"モンステラ"}`),
		ValidFrom: p.ValidFrom, DedupeKey: p.DedupeKey, Status: domain.SuggestionPending,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

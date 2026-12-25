package job_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/job"
)

type stubAdvisor struct {
	id       string
	triggers []advisor.Trigger
}

func (a stubAdvisor) ID() string                  { return a.id }
func (a stubAdvisor) Triggers() []advisor.Trigger { return a.triggers }
func (a stubAdvisor) Advise(context.Context, advisor.Context) ([]advisor.Proposal, error) {
	return nil, nil
}

type fakeHouseholdLister struct {
	ids   []uuid.UUID
	err   error
	calls int
}

func (f *fakeHouseholdLister) AdviceHouseholdIDs(context.Context) ([]uuid.UUID, error) {
	f.calls++
	return f.ids, f.err
}

type householdEvaluation struct {
	household uuid.UUID
	trigger   advisor.Trigger
}

type fakeEvaluator struct {
	evaluated []householdEvaluation
}

func (f *fakeEvaluator) EvaluateHousehold(_ context.Context, householdID uuid.UUID, trigger advisor.Trigger) {
	f.evaluated = append(f.evaluated, householdEvaluation{householdID, trigger})
}

func registry(t *testing.T, advisors ...advisor.Advisor) *advisor.Registry {
	t.Helper()
	r, err := advisor.NewRegistry(advisors...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestDailyAdvice_Run(t *testing.T) {
	t.Parallel()
	households := []uuid.UUID{uuid.New(), uuid.New()}

	// 世帯ごとに評価する。屋外の助言を、規則ごとに世帯に1件にまとめるため（weather-advice 要件11-1）
	t.Run("毎日のきっかけのプロバイダがあれば、世帯ごとに評価する", func(t *testing.T) {
		t.Parallel()
		lister, eval := &fakeHouseholdLister{ids: households}, &fakeEvaluator{}
		r := registry(t, stubAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}})
		res, err := job.NewDailyAdvice(r, lister, eval).Run(t.Context())
		if err != nil || res != (job.Result{Processed: 2}) {
			t.Errorf("result = %+v, err = %v", res, err)
		}
		want := []householdEvaluation{{households[0], advisor.TriggerDaily}, {households[1], advisor.TriggerDaily}}
		if !slices.Equal(eval.evaluated, want) {
			t.Errorf("evaluated = %+v", eval.evaluated)
		}
	})

	t.Run("対象のプロバイダがなければ（MVP）、世帯も読まずに終わる", func(t *testing.T) {
		t.Parallel()
		lister, eval := &fakeHouseholdLister{ids: households}, &fakeEvaluator{}
		// 植え替えのプロバイダは、毎日のきっかけでは呼ばない
		r := registry(t, advisor.Repotting{})
		res, err := job.NewDailyAdvice(r, lister, eval).Run(t.Context())
		if err != nil || res != (job.Result{}) || lister.calls != 0 || len(eval.evaluated) != 0 {
			t.Errorf("result = %+v, err = %v, calls = %d, evaluated = %d", res, err, lister.calls, len(eval.evaluated))
		}
	})

	t.Run("世帯を読めなければエラーを返す", func(t *testing.T) {
		t.Parallel()
		r := registry(t, stubAdvisor{id: "weather.v1", triggers: []advisor.Trigger{advisor.TriggerDaily}})
		if _, err := job.NewDailyAdvice(r, &fakeHouseholdLister{err: errors.New("db down")}, &fakeEvaluator{}).Run(t.Context()); err == nil {
			t.Error("err = nil")
		}
	})
}

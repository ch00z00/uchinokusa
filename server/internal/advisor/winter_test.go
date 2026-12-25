package advisor_test

import (
	"reflect"
	"slices"
	"testing"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

func TestWinter_IDAndTriggers(t *testing.T) {
	t.Parallel()
	w := advisor.Winter{}
	if w.ID() != "winter.v1" || w.ID() != advisor.WinterAdvisorID {
		t.Errorf("ID() = %q", w.ID())
	}
	// 天気によらず、日が変わったら作り直す。屋外に移した・室内に戻したときも作り直す
	if got := w.Triggers(); !slices.Equal(got, []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerPlacementChanged}) {
		t.Errorf("Triggers() = %v", got)
	}
}

func TestWinter_Advise(t *testing.T) {
	t.Parallel()
	christmas := civil.Date{Year: 2026, Month: 12, Day: 25}
	july := civil.Date{Year: 2026, Month: 7, Day: 1}
	warning := func(on civil.Date, start, end int) advisor.Proposal {
		return advisor.Proposal{
			Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
			MessageKey: "winter.winter_indoor",
			ReasonKey:  "winter.winter_indoor.reason", ReasonParams: map[string]any{"seasonStart": start, "seasonEnd": end},
			ValidFrom: on, ValidUntil: on,
			GroupKey: "winter:winter_indoor",
		}
	}
	// winterContext は、on の日の、冬は室内で管理する種類の屋外の植物で、予報のない（世帯の地域が未設定の）評価の情報である
	winterContext := func(on civil.Date, h domain.Hemisphere) advisor.Context {
		in := coldContext(on, nil, nil)
		in.Household.Hemisphere = h
		in.Forecast = nil
		return in
	}

	tests := []struct {
		name string
		in   advisor.Context
		want []advisor.Proposal
	}{
		{"北半球の冬の期間は、予報がなくても、屋外の冬は室内で管理する種類に警告する",
			winterContext(christmas, domain.HemisphereNorth), []advisor.Proposal{warning(christmas, 12, 2)}},
		{"暖かい日の予報があっても出す（天気によらない）", func() advisor.Context {
			in := coldContext(christmas, f64(15), nil)
			in.Forecast.Days[0].TempMaxC = f64(22)
			return in
		}(), []advisor.Proposal{warning(christmas, 12, 2)}},
		{"北半球の冬の前の日（11月30日）は出さない", winterContext(civil.Date{Year: 2026, Month: 11, Day: 30}, domain.HemisphereNorth), nil},
		{"北半球の冬の最後の日（2月末日）は出す", winterContext(civil.Date{Year: 2027, Month: 2, Day: 28}, domain.HemisphereNorth),
			[]advisor.Proposal{warning(civil.Date{Year: 2027, Month: 2, Day: 28}, 12, 2)}},
		{"南半球の冬の期間（7月）は、6〜8月として出す", winterContext(july, domain.HemisphereSouth), []advisor.Proposal{warning(july, 6, 8)}},
		{"南半球の12月は出さない", winterContext(christmas, domain.HemisphereSouth), nil},
		{"室内の植物には出さない", func() advisor.Context {
			in := winterContext(christmas, domain.HemisphereNorth)
			in.Location = weatherIndoors
			return in
		}(), nil},
		{"置き場所が未設定なら出さない", func() advisor.Context {
			in := winterContext(christmas, domain.HemisphereNorth)
			in.Location = nil
			return in
		}(), nil},
		{"冬は室内で管理すると確かめられていない種類には出さない（要件10-3）", func() advisor.Context {
			in := winterContext(christmas, domain.HemisphereNorth)
			in.Species = &domain.Species{Slug: "schefflera"}
			return in
		}(), nil},
		{"植物マスタと紐づかない植物には出さない", func() advisor.Context {
			in := winterContext(christmas, domain.HemisphereNorth)
			in.Species = nil
			return in
		}(), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := advisor.Winter{}.Advise(t.Context(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Fatalf("Advise() =\n%+v\nwant\n%+v", got, tt.want)
			}
			for _, p := range got {
				if err := p.Validate(); err != nil {
					t.Errorf("proposal is invalid: %v", err)
				}
			}
		})
	}
}

package advisor

import (
	"context"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// WinterAdvisorID は、冬の取り込みの警告のプロバイダの ID である。
const WinterAdvisorID = "winter.v1"

// Winter は、冬の取り込みの警告のプロバイダである（weather-advice の WinterAdvisor、要件10）。
// 天気の予報を使わないので、世帯の地域が未設定・予報が取れない世帯にも出す。
type Winter struct{}

func (Winter) ID() string { return WinterAdvisorID }

// Triggers は、日次と、置き場所の変化である。予報によらないので、予報の更新では呼ばない。
func (Winter) Triggers() []Trigger { return []Trigger{TriggerDaily, TriggerPlacementChanged} }

// Advise は、冬の期間に、屋外の、冬は室内で管理する種類の植物へ、天気によらず毎日、警告を返す（要件10-1・10-3）。
// 規則ごとに世帯に1件にまとめるので（要件10-5・11-1）、まとめの鍵を winter:winter_indoor にし、植物名は文言に入れない。
// 理由には、冬の期間の最初と最後の月を入れる（要件10-9。北半球は12と2、南半球は6と8）。
func (Winter) Advise(_ context.Context, in Context) ([]Proposal, error) {
	if in.Location == nil || in.Location.IsIndoor || !winterIndoor(in.Species) {
		return nil, nil
	}
	start, end, ok := domain.WinterSeason(in.Today, in.Household.Hemisphere)
	if !ok {
		return nil, nil
	}
	return []Proposal{{
		Kind:         domain.SuggestionDo,
		Action:       domain.SuggestionInfo,
		MessageKey:   "winter.winter_indoor",
		ReasonKey:    "winter.winter_indoor.reason",
		ReasonParams: map[string]any{"seasonStart": int(start.Month), "seasonEnd": int(end.Month)},
		ValidFrom:    in.Today,
		ValidUntil:   in.Today,
		GroupKey:     domain.GroupWinterIndoor,
	}}, nil
}

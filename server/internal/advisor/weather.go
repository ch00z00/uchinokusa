package advisor

import (
	"context"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// WeatherAdvisorID は、天気の助言のプロバイダの ID である。
const WeatherAdvisorID = "weather.v1"

// Weather は、天気の助言のプロバイダである（weather-advice の WeatherAdvisor、要件4〜6）。
// 世帯の地点の今日の予報と、植物の置き場所から、規則ごとに0か1件の提案を返す。しきい値は Rules から読み、
// nil の規則は使わない（要件8-2）。いま使う規則は、出典のある暑さと風だけである（docs/decisions/0041）。
type Weather struct {
	Rules WeatherRules
}

func (Weather) ID() string { return WeatherAdvisorID }

// Triggers は、日次（日が変わったら保存済みの予報で作り直す）と、予報の更新である。
func (Weather) Triggers() []Trigger { return []Trigger{TriggerDaily, TriggerWeatherUpdated} }

// Advise は、今日の予報から提案を作る。置き場所が未設定・予報がない・今日の予報がないときは、何も出さない（要件4-5）。
// 規則の順は、設計の表の順にする。
func (w Weather) Advise(_ context.Context, in Context) ([]Proposal, error) {
	if in.Location == nil || in.Forecast == nil {
		return nil, nil
	}
	day, ok := in.Forecast.Day(in.Today)
	if !ok {
		return nil, nil
	}
	var out []Proposal
	if !in.Location.IsIndoor {
		// heat_outdoor：最高気温がしきい値を超える（出典の「35℃を超える」。docs/decisions/0041）
		if th, v := w.Rules.HeatC, day.TempMaxC; th != nil && v != nil && *v > th.Value {
			out = append(out, outdoorInfo(in, "heat_outdoor", map[string]any{"tempMax": *v, "threshold": th.Value}))
		}
		// wind_outdoor：最大の風速（平均風速）がしきい値以上（気象庁の区分は平均風速。docs/decisions/0041）
		if th, v := w.Rules.WindMS, day.WindMaxMS; th != nil && v != nil && *v >= th.Value {
			out = append(out, outdoorInfo(in, "wind_outdoor", map[string]any{"windMax": *v, "threshold": th.Value}))
		}
	}
	return out, nil
}

// outdoorInfo は、屋外の植物への、今日だけ有効な情報の提案である。理由には、もとにした予報の値としきい値を入れる（要件8-4）。
// 規則ごとに世帯に1件にまとめるので（要件11-1）、まとめの鍵を weather:{規則のID} にし、植物名は文言に入れない。
// 重複防止のキーは、保存のときに「まとめの鍵:日付」で作る（見送りはメンバーごとの非表示で、翌日は新しい1件になる）。
func outdoorInfo(in Context, rule string, reason map[string]any) Proposal {
	return Proposal{
		Kind:         domain.SuggestionDo,
		Action:       domain.SuggestionInfo,
		MessageKey:   "weather." + rule,
		ReasonKey:    "weather." + rule + ".reason",
		ReasonParams: reason,
		ValidFrom:    in.Today,
		ValidUntil:   in.Today,
		GroupKey:     "weather:" + rule,
	}
}

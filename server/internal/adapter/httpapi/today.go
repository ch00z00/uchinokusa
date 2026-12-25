package httpapi

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi/oapi"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// TodayService は、今日やること一覧を返す（実装は app.TodayService）。
type TodayService interface {
	List(ctx context.Context, userID, householdID uuid.UUID, date *string) (domain.TodayList, error)
}

func (s *server) GetToday(ctx context.Context, req oapi.GetTodayRequestObject) (oapi.GetTodayResponseObject, error) {
	list, err := s.today.List(ctx, currentUser(ctx).ID, req.HouseholdId, req.Params.Date)
	if err != nil {
		return nil, err
	}
	// plantAdvice・householdAdvice は必須の配列なので、なくても null ではなく [] にする
	out := oapi.GetToday200JSONResponse{
		Date: toDate(list.Date), Items: make([]oapi.TodayItem, len(list.Items)),
		PlantAdvice: make([]oapi.PlantAdvice, len(list.PlantAdvice)), HouseholdAdvice: make([]oapi.HouseholdAdvice, len(list.HouseholdAdvice)),
	}
	for i, item := range list.Items {
		out.Items[i] = toTodayItem(item)
	}
	for i, a := range list.PlantAdvice {
		out.PlantAdvice[i] = oapi.PlantAdvice{PlantId: a.PlantID, PlantName: a.PlantName, Suggestion: toSuggestion(a.Suggestion)}
	}
	for i, a := range list.HouseholdAdvice {
		plants := make([]oapi.AdvicePlant, len(a.Plants))
		for j, p := range a.Plants {
			plants[j] = oapi.AdvicePlant{PlantId: p.ID, PlantName: p.Name}
		}
		out.HouseholdAdvice[i] = oapi.HouseholdAdvice{Suggestion: toSuggestion(a.Suggestion), Plants: plants}
	}
	if list.Weather != nil {
		w := toTodayWeather(*list.Weather)
		out.Weather = &w
	}
	if list.Next != nil {
		next := toTodayItem(*list.Next)
		out.Next = &next
	}
	return out, nil
}

func toTodayItem(item domain.TodayItem) oapi.TodayItem {
	out := oapi.TodayItem{
		Task: toCareTask(item.Task),
		Plant: oapi.TodayPlant{
			Id:           item.Task.PlantID,
			Name:         item.PlantName,
			LocationId:   omitNilUUID(item.LocationID),
			LocationName: omitEmptyAs[string](item.LocationName),
		},
		OverdueDays: item.OverdueDays,
		Suggestions: make([]oapi.Suggestion, len(item.Suggestions)),
	}
	for i, sg := range item.Suggestions {
		out.Suggestions[i] = toSuggestion(sg)
	}
	return out
}

// toTodayWeather は、今日の天気を応答の形にする。わからない項目（nil）は、応答でも省く。
func toTodayWeather(w domain.TodayWeather) oapi.TodayWeather {
	return oapi.TodayWeather{
		Label:             w.Label,
		Date:              toDate(w.Day.Date),
		WeatherCode:       w.Day.WeatherCode,
		TempMaxC:          toFloat32(w.Day.TempMaxC),
		TempMinC:          toFloat32(w.Day.TempMinC),
		PrecipProbability: w.Day.PrecipProbabilityPc,
		HumidityMean:      w.Day.HumidityMeanPc,
		FetchedAt:         w.FetchedAt.UTC(),
		Stale:             w.Stale,
		Provider:          w.Provider,
	}
}

// toFloat32 は、API 定義の number（生成された型は float32）に合わせる。気温は 0.1℃ に丸めて保存しているので、精度は足りる。
func toFloat32(v *float64) *float32 {
	if v == nil {
		return nil
	}
	f := float32(*v)
	return &f
}

// toParams は、i18n のパラメーター（DB の jsonb）を、レスポンスのオブジェクトにする。空や読めない値は {} にする。
func toParams(raw json.RawMessage) map[string]any {
	params := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &params) // DB の jsonb はオブジェクトとして保存しているので、通常は失敗しない
	}
	return params
}

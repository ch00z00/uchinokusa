package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/logging"
)

// fakeTodayService は、app.TodayService の偽物である。testHousehold なら testTask の1件を、それ以外は次の予定だけを返す。
type fakeTodayService struct {
	dates []*string
	// weather があれば、今日の天気とタスクに結びつかない助言を1件添える（weather-advice タスク 5.1）
	weather bool
}

func (f *fakeTodayService) List(_ context.Context, _, householdID uuid.UUID, date *string) (domain.TodayList, error) {
	f.dates = append(f.dates, date)
	day := civil.Date{Year: 2026, Month: 11, Day: 4}
	item := domain.TodayItem{
		TodayTask:   domain.TodayTask{Task: testTask, PlantName: "モンステラ", LocationID: uuid.MustParse("01920000-0000-7000-8000-0000000000c1"), LocationName: "リビング"},
		OverdueDays: 2,
		Suggestions: []domain.Suggestion{{
			ID: uuid.MustParse("01920000-0000-7000-8000-0000000000b1"), ProviderID: "weather.v1", Kind: domain.SuggestionAvoid, Action: domain.SuggestionSkipToday,
			MessageKey: "weather.rain", MessageParams: json.RawMessage(`{"mm":10}`), ReasonKey: "weather.rain.reason", ValidFrom: day, ValidUntil: day,
			Status: domain.SuggestionPending, TaskID: testTask.ID,
		}},
	}
	if householdID != testHousehold.ID {
		next := item
		next.LocationID, next.LocationName, next.OverdueDays, next.Suggestions = uuid.Nil, "", 0, nil
		return domain.TodayList{Date: day, Items: []domain.TodayItem{}, Next: &next}, nil
	}
	list := domain.TodayList{Date: day, Items: []domain.TodayItem{item}}
	if f.weather {
		list.Weather = &domain.TodayWeather{
			Label: "東京都 世田谷区", Provider: "open-meteo", FetchedAt: time.Date(2026, 11, 4, 4, 30, 0, 0, time.FixedZone("JST", 9*60*60)), Stale: true, // 応答では UTC にする
			Day: domain.WeatherDay{Date: day, WeatherCode: ptrOf(61), TempMaxC: ptrOf(18.3), TempMinC: ptrOf(-2.5), PrecipProbabilityPc: ptrOf(80),
				HumidityMeanPc: ptrOf(72), WindMaxMS: ptrOf(3.0)},
		}
		plant := uuid.MustParse("01920000-0000-7000-8000-0000000000d2")
		list.PlantAdvice = []domain.PlantAdvice{{PlantID: plant, PlantName: "ローズマリー", Suggestion: domain.Suggestion{
			ID: uuid.MustParse("01920000-0000-7000-8000-0000000000b2"), PlantID: plant, ProviderID: "weather.v1", Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
			MessageKey: "weather.heat_outdoor", MessageParams: json.RawMessage(`{"plantName":"ローズマリー"}`), ReasonKey: "weather.heat_outdoor.reason",
			ReasonParams: json.RawMessage(`{"tempMax":36,"threshold":35}`), ValidFrom: day, ValidUntil: day, Status: domain.SuggestionPending,
		}}}
		list.HouseholdAdvice = []domain.HouseholdAdvice{{
			Suggestion: domain.Suggestion{
				ID: uuid.MustParse("01920000-0000-7000-8000-0000000000b3"), ProviderID: "weather.v1", Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
				MessageKey: "weather.wind_outdoor", MessageParams: json.RawMessage(`{}`), ReasonKey: "weather.wind_outdoor.reason",
				ReasonParams: json.RawMessage(`{"threshold":15,"windMax":16}`), ValidFrom: day, ValidUntil: day, Status: domain.SuggestionPending,
				GroupKey: "weather:wind_outdoor",
			},
			Plants: []domain.AdvicePlant{{ID: plant, Name: "ローズマリー"}, {ID: uuid.MustParse("01920000-0000-7000-8000-0000000000d3"), Name: "レモン"}},
		}}
	}
	return list, nil
}

func newTodayRouter(t *testing.T, today *fakeTodayService) http.Handler {
	t.Helper()
	logger := slog.New(logging.NewHandler(&bytes.Buffer{}, slog.LevelInfo))
	return httpapi.NewRouter(httpapi.Deps{Logger: logger, Verifier: fakeVerifier{}, Accounts: &fakeAccounts{}, Today: today})
}

func TestGetToday(t *testing.T) {
	t.Parallel()

	t.Run("項目に、タスク・植物と置き場所・期限切れの日数・提案を入れる", func(t *testing.T) {
		t.Parallel()
		today := &fakeTodayService{}
		rec := serve(t, newTodayRouter(t, today), http.MethodGet, "/v1/households/"+testHousehold.ID.String()+"/today?date=2026-11-04", "Bearer "+validToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		got := decode[struct {
			Date  string
			Items []struct {
				Task        struct{ Id uuid.UUID }
				Plant       json.RawMessage
				OverdueDays int
				Suggestions []json.RawMessage
			}
			Next *json.RawMessage
		}](t, rec)
		if got.Date != "2026-11-04" || len(got.Items) != 1 || got.Next != nil {
			t.Fatalf("body = %s", rec.Body.String())
		}
		item := got.Items[0]
		const wantPlant = `{"id":"01920000-0000-7000-8000-0000000000d1","locationId":"01920000-0000-7000-8000-0000000000c1","locationName":"リビング","name":"モンステラ"}`
		wantSuggestion := `{"action":"skip_today","id":"01920000-0000-7000-8000-0000000000b1","kind":"avoid","messageKey":"weather.rain","messageParams":{"mm":10},"mutableForSeason":false,` +
			`"providerId":"weather.v1","reasonKey":"weather.rain.reason","reasonParams":{},"status":"pending","taskId":"` + testTask.ID.String() + `","validFrom":"2026-11-04","validUntil":"2026-11-04"}`
		if item.Task.Id != testTask.ID || string(item.Plant) != wantPlant || item.OverdueDays != 2 || len(item.Suggestions) != 1 || string(item.Suggestions[0]) != wantSuggestion {
			t.Errorf("item = %s\n%s", item.Plant, item.Suggestions)
		}
		if d := today.dates[0]; d == nil || *d != "2026-11-04" {
			t.Errorf("date = %v", d)
		}
	})

	t.Run("タスクに結びつかない助言がなくても、plantAdvice は空の配列で返し、天気がなければ weather を省く", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newTodayRouter(t, &fakeTodayService{}), http.MethodGet, "/v1/households/"+testHousehold.ID.String()+"/today", "Bearer "+validToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		got := decode[map[string]json.RawMessage](t, rec)
		// null ではなく [] で返す（アプリが null を扱わずに済むよう、API 定義で必須の配列にしている）
		if string(got["plantAdvice"]) != "[]" || string(got["householdAdvice"]) != "[]" {
			t.Errorf("plantAdvice = %s, householdAdvice = %s, want []", got["plantAdvice"], got["householdAdvice"])
		}
		if _, ok := got["weather"]; ok {
			t.Errorf("weather = %s, want absent", got["weather"])
		}
	})

	t.Run("今日の天気と、タスクに結びつかない助言を返す。わからない天気の項目は省く", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newTodayRouter(t, &fakeTodayService{weather: true}), http.MethodGet, "/v1/households/"+testHousehold.ID.String()+"/today", "Bearer "+validToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		got := decode[map[string]json.RawMessage](t, rec)
		const wantWeather = `{"date":"2026-11-04","fetchedAt":"2026-11-03T19:30:00Z","humidityMean":72,"label":"東京都 世田谷区","precipProbability":80,` +
			`"provider":"open-meteo","stale":true,"tempMaxC":18.3,"tempMinC":-2.5,"weatherCode":61}`
		if string(got["weather"]) != wantWeather {
			t.Errorf("weather = %s\nwant      %s", got["weather"], wantWeather)
		}
		const wantAdvice = `[{"plantId":"01920000-0000-7000-8000-0000000000d2","plantName":"ローズマリー","suggestion":{"action":"info","id":"01920000-0000-7000-8000-0000000000b2",` +
			`"kind":"do","messageKey":"weather.heat_outdoor","messageParams":{"plantName":"ローズマリー"},"mutableForSeason":false,"plantId":"01920000-0000-7000-8000-0000000000d2",` +
			`"providerId":"weather.v1","reasonKey":"weather.heat_outdoor.reason","reasonParams":{"tempMax":36,"threshold":35},"status":"pending",` +
			`"validFrom":"2026-11-04","validUntil":"2026-11-04"}}]`
		if string(got["plantAdvice"]) != wantAdvice {
			t.Errorf("plantAdvice = %s\nwant          %s", got["plantAdvice"], wantAdvice)
		}
		// まとめた助言は、植物を持たない提案と、対象の植物の一覧（weather-advice 要件11-1）
		const wantHousehold = `[{"plants":[{"plantId":"01920000-0000-7000-8000-0000000000d2","plantName":"ローズマリー"},` +
			`{"plantId":"01920000-0000-7000-8000-0000000000d3","plantName":"レモン"}],` +
			`"suggestion":{"action":"info","id":"01920000-0000-7000-8000-0000000000b3","kind":"do","messageKey":"weather.wind_outdoor","messageParams":{},"mutableForSeason":false,` +
			`"providerId":"weather.v1","reasonKey":"weather.wind_outdoor.reason","reasonParams":{"threshold":15,"windMax":16},"status":"pending",` +
			`"validFrom":"2026-11-04","validUntil":"2026-11-04"}}]`
		if string(got["householdAdvice"]) != wantHousehold {
			t.Errorf("householdAdvice = %s\nwant              %s", got["householdAdvice"], wantHousehold)
		}
	})

	t.Run("今日やることがなければ、空の items と次の予定を返す", func(t *testing.T) {
		t.Parallel()
		today := &fakeTodayService{}
		rec := serve(t, newTodayRouter(t, today), http.MethodGet, "/v1/households/"+uuid.Must(uuid.NewV7()).String()+"/today", "Bearer "+validToken, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		got := decode[struct {
			Items []json.RawMessage
			Next  *struct {
				Plant       map[string]any
				Suggestions []json.RawMessage
			}
		}](t, rec)
		if got.Items == nil || len(got.Items) != 0 || got.Next == nil || got.Next.Plant["locationId"] != nil || got.Next.Suggestions == nil {
			t.Errorf("body = %s", rec.Body.String())
		}
		if today.dates[0] != nil {
			t.Errorf("date = %v, want nil", *today.dates[0])
		}
	})
}

func ptrOf[T any](v T) *T { return &v }

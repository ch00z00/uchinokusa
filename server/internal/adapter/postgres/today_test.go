package postgres_test

import (
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// todayFixture は、home に次のタスクを持つ。今日は 2026-11-04 とする。
//   - モンステラ（リビング）：水やり 11/4、肥料 11/10
//   - ポトス（置き場所なし）：水やり 10/30
//   - 対象外：一時停止・削除したタスク、アーカイブした植物のタスク、ほかの世帯のタスク（どれも 11/1）
type todayFixture struct {
	taskFixture
	today                                 *postgres.TodayRepository
	monsteraWatering, fertilizing, pothos domain.CareTask
}

var todayDate = civil.Date{Year: 2026, Month: 11, Day: 4}

func newTodayFixture(t *testing.T) todayFixture {
	t.Helper()
	f := todayFixture{taskFixture: newTaskFixture(t)}
	f.today = postgres.NewTodayRepository(f.pool)
	f.exec(`UPDATE plants SET location_id = $2 WHERE id = $1`, f.monsteraPlant, f.living)

	f.monsteraWatering = f.createTask(f.monsteraPlant, wateringDraft)
	fertilizing := wateringDraft
	fertilizing.Kind, fertilizing.NextDueOn = domain.CareFertilizing, civil.Date{Year: 2026, Month: 11, Day: 10}
	f.fertilizing = f.createTask(f.monsteraPlant, fertilizing)
	pothos := wateringDraft
	pothos.NextDueOn = civil.Date{Year: 2026, Month: 10, Day: 30}
	f.pothos = f.createTask(f.pothosPlant, pothos)

	f.addTask(f.monsteraPlant, "2026-11-01", "paused", false)
	f.addTask(f.monsteraPlant, "2026-11-01", "active", true)
	archived := f.create("アーカイブした植物", domain.PlantProfile{})
	f.exec(`UPDATE plants SET archived_at = now() WHERE id = $1`, archived.ID)
	f.addTask(archived.ID, "2026-11-01", "active", false)
	otherPlant := uuid.MustParse(f.plant(f.other.String(), nil))
	f.addTask(otherPlant, "2026-11-01", "active", false)
	return f
}

func TestTodayRepository_Due(t *testing.T) {
	t.Parallel()
	f := newTodayFixture(t)

	got, err := f.today.Due(f.ctx, f.home, todayDate)
	if err != nil {
		t.Fatal(err)
	}
	// 期限切れの古いものから
	if len(got) != 2 || got[0].Task.ID != f.pothos.ID || got[1].Task.ID != f.monsteraWatering.ID {
		t.Fatalf("due = %+v", got)
	}
	if got[1].PlantName != "モンステラ" || got[1].LocationID != f.living || got[1].LocationName == "" || got[1].Task.CycleSeq != 1 {
		t.Errorf("monstera = %+v", got[1])
	}
	if got[0].PlantName != "ポトス" || got[0].LocationID != uuid.Nil || got[0].LocationName != "" {
		t.Errorf("pothos = %+v", got[0])
	}
}

func TestTodayRepository_Next(t *testing.T) {
	t.Parallel()
	f := newTodayFixture(t)

	next, ok, err := f.today.Next(f.ctx, f.home, todayDate)
	if err != nil || !ok || next.Task.ID != f.fertilizing.ID {
		t.Errorf("next = %+v, %v, %v; want fertilizing", next, ok, err)
	}
	if _, ok, err := f.today.Next(f.ctx, f.home, civil.Date{Year: 2026, Month: 11, Day: 10}); err != nil || ok {
		t.Errorf("after the last task: ok = %v, %v; want none", ok, err)
	}
}

func TestTodayRepository_TaskSuggestions(t *testing.T) {
	t.Parallel()
	f := newTodayFixture(t)
	add := func(task uuid.UUID, kind, status, from string, until *string, key string) {
		f.exec(`INSERT INTO suggestions (household_id, plant_id, task_id, provider_id, kind, action, condition_text, message_key, message_params, reason_key, valid_from, valid_until, status, dedupe_key)
			SELECT household_id, plant_id, id, 'weather.v1', $2, 'skip_today', '雨なら', 'm', '{"mm": 10}', 'r', $3, $4, $5, $6 FROM care_tasks WHERE id = $1`,
			task, kind, from, until, status, key)
	}
	add(f.monsteraWatering.ID, "avoid", "pending", "2026-11-04", ptrTo("2026-11-04"), "a")
	add(f.pothos.ID, "conditional", "pending", "2026-11-01", nil, "b")
	add(f.monsteraWatering.ID, "do", "pending", "2026-11-01", nil, "c")                    // 実施をすすめる提案は載せない
	add(f.monsteraWatering.ID, "avoid", "dismissed", "2026-11-01", nil, "d")               // 見送った
	add(f.monsteraWatering.ID, "avoid", "pending", "2026-11-01", ptrTo("2026-11-03"), "e") // 期限切れ
	add(f.monsteraWatering.ID, "avoid", "pending", "2026-11-05", nil, "f")                 // まだ有効でない
	add(f.fertilizing.ID, "avoid", "pending", "2026-11-01", nil, "g")                      // 一覧に載らないタスク

	got, err := f.today.TaskSuggestions(f.ctx, f.home, []uuid.UUID{f.monsteraWatering.ID, f.pothos.ID}, todayDate)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("suggestions = %+v", got)
	}
	s := got[0]
	if s.TaskID != f.monsteraWatering.ID || s.Kind != domain.SuggestionAvoid || s.Action != domain.SuggestionSkipToday || s.ConditionText != "雨なら" ||
		string(s.MessageParams) != `{"mm": 10}` || s.ValidUntil != todayDate {
		t.Errorf("suggestion = %+v", s)
	}
	if got[1].TaskID != f.pothos.ID || got[1].ValidUntil != (civil.Date{}) {
		t.Errorf("suggestion = %+v", got[1])
	}
}

// weather-advice タスク 5.1。home の地点に 11/3〜11/5 の予報を置き、11/4 の分だけを返す
func TestTodayRepository_Weather(t *testing.T) {
	t.Parallel()
	f := newTodayFixture(t)
	weather := postgres.NewWeatherRepository(f.pool)
	home := domain.GridPoint{Lat: 35.7, Lon: 139.7}
	away := domain.GridPoint{Lat: 35.7, Lon: 135.5} // 緯度は同じで、経度だけ違う
	fetched := time.Date(2026, 11, 3, 19, 30, 0, 0, time.UTC)
	forecast := func(p domain.GridPoint, days ...civil.Date) {
		t.Helper()
		fc := domain.Forecast{Point: p, Provider: "open-meteo", FetchedAt: fetched}
		for _, d := range days {
			maxC := float64(d.Day) // 日ごとに違う値にして、今日の分を返したかを見分ける
			fc.Days = append(fc.Days, domain.WeatherDay{Date: d, WeatherCode: ptrOf(61), TempMaxC: &maxC, TempMinC: ptrOf(8.5),
				PrecipProbabilityPc: ptrOf(80), HumidityMeanPc: ptrOf(72)})
		}
		if _, _, err := weather.Replace(f.ctx, fc); err != nil {
			t.Fatal(err)
		}
	}
	get := func() (domain.TodayWeather, bool) {
		t.Helper()
		got, ok, err := f.today.Weather(f.ctx, f.home, todayDate)
		if err != nil {
			t.Fatal(err)
		}
		return got, ok
	}
	yesterday, tomorrow := todayDate.AddDays(-1), todayDate.AddDays(1)

	// 地点がなければ返さない（ほかの地点に今日の予報があっても）
	forecast(away, todayDate)
	if got, ok := get(); ok {
		t.Fatalf("without a point: got %+v", got)
	}
	// 地点はあるが、今日の予報がなければ返さない
	f.exec(`UPDATE households SET region_prefecture = '東京都', region_city = '世田谷区', weather_status = 'active', weather_lat = 35.7, weather_lon = 139.7 WHERE id = $1`, f.home)
	forecast(home, tomorrow)
	if got, ok := get(); ok {
		t.Fatalf("without today's forecast: got %+v", got)
	}

	forecast(home, yesterday, todayDate, tomorrow)
	got, ok := get()
	if !ok {
		t.Fatal("with today's forecast: not found")
	}
	d := got.Day
	if got.Label != "東京都 世田谷区" || got.Provider != "open-meteo" || !got.FetchedAt.Equal(fetched) || got.Stale ||
		d.Date != todayDate || *d.TempMaxC != 4 || *d.TempMinC != 8.5 || *d.WeatherCode != 61 || *d.PrecipProbabilityPc != 80 || *d.HumidityMeanPc != 72 {
		t.Errorf("weather = %+v, day = %+v", got, d)
	}
}

// weather-advice タスク 5.1。タスクに結びつかない、今日有効な未回答の提案だけを、植物名つきで返す
func TestTodayRepository_PlantAdvice(t *testing.T) {
	t.Parallel()
	f := newTodayFixture(t)
	add := func(household, plant, task any, action, status, from string, until *string, key string) {
		t.Helper()
		f.exec(`INSERT INTO suggestions (household_id, plant_id, task_id, provider_id, kind, action, task_kind, task_interval_value, task_interval_unit,
			message_key, message_params, reason_key, valid_from, valid_until, status, dedupe_key)
			VALUES ($1, $2, $3, 'weather.v1', 'do', $4, CASE WHEN $4 = 'create_task' THEN 'repotting' END, CASE WHEN $4 = 'create_task' THEN 1 END,
			CASE WHEN $4 = 'create_task' THEN 'month' END, 'weather.heat_outdoor', '{"plantName": "x"}', 'r', $5, $6, $7, $8)`,
			household, plant, task, action, from, until, status, key)
	}
	add(f.home, f.monsteraPlant, nil, "info", "pending", "2026-11-04", ptrTo("2026-11-04"), "a")
	add(f.home, f.pothosPlant, nil, "info", "pending", "2026-11-01", nil, "b")
	add(f.home, f.monsteraPlant, nil, "create_task", "pending", "2026-11-01", nil, "c")            // タスクを作る提案は、植物の画面で扱う
	add(f.home, f.monsteraPlant, f.monsteraWatering.ID, "info", "pending", "2026-11-04", nil, "d") // タスクへの提案は、各項目に入る
	add(f.home, f.monsteraPlant, nil, "info", "dismissed", "2026-11-04", nil, "e")                 // 見送った
	add(f.home, f.monsteraPlant, nil, "info", "expired", "2026-11-04", nil, "f")                   // 撤回した
	add(f.home, f.monsteraPlant, nil, "info", "pending", "2026-11-01", ptrTo("2026-11-03"), "g")   // 期限切れ
	add(f.home, f.monsteraPlant, nil, "info", "pending", "2026-11-05", nil, "h")                   // まだ有効でない
	archived := f.create("アーカイブした植物2", domain.PlantProfile{})
	f.exec(`UPDATE plants SET archived_at = now() WHERE id = $1`, archived.ID)
	add(f.home, archived.ID, nil, "info", "pending", "2026-11-04", nil, "i") // アーカイブした植物
	otherPlant := uuid.MustParse(f.plant(f.other.String(), nil))
	add(f.other, otherPlant, nil, "info", "pending", "2026-11-04", nil, "j") // ほかの世帯

	got, err := f.today.PlantAdvice(f.ctx, f.home, todayDate)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("plant advice = %+v", got)
	}
	a := got[0]
	if a.PlantID != f.monsteraPlant || a.PlantName != "モンステラ" || a.Suggestion.DedupeKey != "a" || a.Suggestion.PlantID != f.monsteraPlant ||
		a.Suggestion.MessageKey != "weather.heat_outdoor" || string(a.Suggestion.MessageParams) != `{"plantName": "x"}` || a.Suggestion.ValidUntil != todayDate {
		t.Errorf("advice[0] = %+v", a)
	}
	if got[1].PlantID != f.pothosPlant || got[1].PlantName != "ポトス" || got[1].Suggestion.DedupeKey != "b" {
		t.Errorf("advice[1] = %+v", got[1])
	}
}

func ptrTo(s string) *string { return &s }

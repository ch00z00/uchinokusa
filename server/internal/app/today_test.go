package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// fakeToday は、app.TodayRepository の偽物である。due を今日やることに、next を直近の次の予定として返す。
type fakeToday struct {
	due         []domain.TodayTask
	next        *domain.TodayTask
	suggestions []domain.Suggestion
	dates       []civil.Date
	taskIDs     []uuid.UUID
	weather     *domain.TodayWeather
	advice      []domain.PlantAdvice
	// weatherDates・adviceDates は、天気と助言を問い合わせた日付である
	weatherDates, adviceDates []civil.Date
	// householdAdvice は、メンバーごとのまとめた助言である（weather-advice 要件11）
	householdAdvice map[uuid.UUID][]domain.HouseholdAdvice
	householdDates  []civil.Date
}

func (f *fakeToday) TimeZoneOf(context.Context, uuid.UUID) (string, error) { return "Asia/Tokyo", nil }

func (f *fakeToday) Due(_ context.Context, _ uuid.UUID, today civil.Date) ([]domain.TodayTask, error) {
	f.dates = append(f.dates, today)
	return f.due, nil
}

func (f *fakeToday) Next(context.Context, uuid.UUID, civil.Date) (domain.TodayTask, bool, error) {
	if f.next == nil {
		return domain.TodayTask{}, false, nil
	}
	return *f.next, true, nil
}

func (f *fakeToday) TaskSuggestions(_ context.Context, _ uuid.UUID, taskIDs []uuid.UUID, _ civil.Date) ([]domain.Suggestion, error) {
	f.taskIDs = taskIDs
	return f.suggestions, nil
}

func (f *fakeToday) Weather(_ context.Context, _ uuid.UUID, today civil.Date) (domain.TodayWeather, bool, error) {
	f.weatherDates = append(f.weatherDates, today)
	if f.weather == nil {
		return domain.TodayWeather{}, false, nil
	}
	return *f.weather, true, nil
}

func (f *fakeToday) PlantAdvice(_ context.Context, _ uuid.UUID, today civil.Date) ([]domain.PlantAdvice, error) {
	f.adviceDates = append(f.adviceDates, today)
	return f.advice, nil
}

func (f *fakeToday) HouseholdAdvice(_ context.Context, _, userID uuid.UUID, today civil.Date) ([]domain.HouseholdAdvice, error) {
	f.householdDates = append(f.householdDates, today)
	return f.householdAdvice[userID], nil
}

func newTodayService(f householdFixture, repo *fakeToday) *app.TodayService {
	return app.NewTodayService(repo, f.authz, func() time.Time { return taskNow })
}

func TestTodayService_List(t *testing.T) {
	t.Parallel()
	watering, fertilizing := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	due := []domain.TodayTask{
		{Task: domain.CareTask{ID: watering, NextDueOn: civil.Date{Year: 2026, Month: 11, Day: 1}}},
		{Task: domain.CareTask{ID: fertilizing, NextDueOn: civil.Date{Year: 2026, Month: 11, Day: 5}}},
	}

	t.Run("閲覧者も見られ、送った日付で、期限切れの日数と提案を添える", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		avoid := domain.Suggestion{ID: uuid.Must(uuid.NewV7()), TaskID: fertilizing, Kind: domain.SuggestionAvoid}
		repo := &fakeToday{due: due, suggestions: []domain.Suggestion{avoid}}
		got, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, ptr("2026-11-05"))
		if err != nil {
			t.Fatal(err)
		}
		if got.Date != (civil.Date{Year: 2026, Month: 11, Day: 5}) || len(got.Items) != 2 || got.Next != nil {
			t.Fatalf("got %+v", got)
		}
		if got.Items[0].OverdueDays != 4 || len(got.Items[0].Suggestions) != 0 {
			t.Errorf("items[0] = %+v", got.Items[0])
		}
		if got.Items[1].OverdueDays != 0 || len(got.Items[1].Suggestions) != 1 || got.Items[1].Suggestions[0].ID != avoid.ID {
			t.Errorf("items[1] = %+v", got.Items[1])
		}
		if len(repo.taskIDs) != 2 || repo.taskIDs[0] != watering || repo.taskIDs[1] != fertilizing {
			t.Errorf("taskIDs = %v", repo.taskIDs)
		}
	})

	t.Run("日付を省くと、世帯のタイムゾーンでの今日にする", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		repo := &fakeToday{due: due}
		if _, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, nil); err != nil {
			t.Fatal(err)
		}
		if repo.dates[0] != (civil.Date{Year: 2026, Month: 11, Day: 4}) {
			t.Errorf("date = %v, want 2026-11-04 (Asia/Tokyo)", repo.dates[0])
		}
	})

	t.Run("今日やることがなければ、直近の次の予定を返す", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		next := domain.TodayTask{Task: domain.CareTask{ID: watering, NextDueOn: civil.Date{Year: 2026, Month: 11, Day: 8}}}
		repo := &fakeToday{next: &next}
		got, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Items) != 0 || got.Items == nil || got.Next == nil || got.Next.Task.ID != watering || got.Next.OverdueDays != 0 {
			t.Errorf("got %+v", got)
		}
		// 提案は今日やることにだけ添える
		if repo.taskIDs != nil {
			t.Errorf("taskIDs = %v, want not queried", repo.taskIDs)
		}
	})

	// weather-advice タスク 5.1。taskNow は 2026-11-04 の日本時間
	weather := func(fetchedAt time.Time) *domain.TodayWeather {
		return &domain.TodayWeather{Label: "東京都 世田谷区", Day: domain.WeatherDay{Date: civil.Date{Year: 2026, Month: 11, Day: 4}},
			Provider: "open-meteo", FetchedAt: fetchedAt}
	}
	advice := []domain.PlantAdvice{{PlantID: uuid.Must(uuid.NewV7()), PlantName: "ローズマリー",
		Suggestion: domain.Suggestion{ID: uuid.Must(uuid.NewV7()), ProviderID: "weather.v1"}}}

	t.Run("今日の天気とタスクに結びつかない助言を、今日の日付で読んで添える", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		repo := &fakeToday{due: due, weather: weather(taskNow.Add(-12 * time.Hour)), advice: advice}
		got, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Weather == nil || got.Weather.Label != "東京都 世田谷区" || got.Weather.Provider != "open-meteo" || got.Weather.Stale {
			t.Errorf("weather = %+v, want the stored forecast, not stale at exactly 12 hours", got.Weather)
		}
		if len(got.PlantAdvice) != 1 || got.PlantAdvice[0].PlantName != "ローズマリー" {
			t.Errorf("plantAdvice = %+v", got.PlantAdvice)
		}
		today := civil.Date{Year: 2026, Month: 11, Day: 4}
		if len(repo.weatherDates) != 1 || repo.weatherDates[0] != today || len(repo.adviceDates) != 1 || repo.adviceDates[0] != today {
			t.Errorf("weather dates = %v, advice dates = %v, want [%v]", repo.weatherDates, repo.adviceDates, today)
		}
	})

	t.Run("送った日付があれば、その日の天気と助言を読む", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		repo := &fakeToday{due: due}
		if _, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, ptr("2026-11-05")); err != nil {
			t.Fatal(err)
		}
		day := civil.Date{Year: 2026, Month: 11, Day: 5}
		if len(repo.weatherDates) != 1 || repo.weatherDates[0] != day || len(repo.adviceDates) != 1 || repo.adviceDates[0] != day {
			t.Errorf("weather dates = %v, advice dates = %v, want [%v]", repo.weatherDates, repo.adviceDates, day)
		}
	})

	t.Run("取得から12時間を過ぎた予報は、古いと示す", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		repo := &fakeToday{due: due, weather: weather(taskNow.Add(-12*time.Hour - time.Minute))}
		got, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Weather == nil || !got.Weather.Stale {
			t.Errorf("weather = %+v, want stale", got.Weather)
		}
	})

	t.Run("今日やることがない日も、天気と助言を添える", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		repo := &fakeToday{weather: weather(taskNow), advice: advice}
		got, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Weather == nil || len(got.PlantAdvice) != 1 {
			t.Errorf("weather = %+v, plantAdvice = %+v", got.Weather, got.PlantAdvice)
		}
	})

	t.Run("地点または今日の予報がなければ、天気は添えず、助言は空", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		got, err := newTodayService(f, &fakeToday{due: due}).List(t.Context(), f.viewer, f.household, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got.Weather != nil || got.PlantAdvice == nil || len(got.PlantAdvice) != 0 {
			t.Errorf("weather = %+v, plantAdvice = %#v, want nil and an empty slice", got.Weather, got.PlantAdvice)
		}
	})

	// まとめた助言は、一覧を読むメンバーの非表示を除いて返す（weather-advice 要件11-2）
	t.Run("まとめた助言を、一覧を読むメンバーのもので、今日の日付で読んで添える", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		heat := domain.HouseholdAdvice{
			Suggestion: domain.Suggestion{ID: uuid.Must(uuid.NewV7()), GroupKey: "weather:heat_outdoor"},
			Plants:     []domain.AdvicePlant{{ID: uuid.Must(uuid.NewV7()), Name: "ローズマリー"}},
		}
		repo := &fakeToday{householdAdvice: map[uuid.UUID][]domain.HouseholdAdvice{f.viewer: {heat}}}
		got, err := newTodayService(f, repo).List(t.Context(), f.viewer, f.household, ptr("2026-11-07"))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.HouseholdAdvice) != 1 || got.HouseholdAdvice[0].Suggestion.ID != heat.Suggestion.ID {
			t.Errorf("householdAdvice = %+v", got.HouseholdAdvice)
		}
		if !slices.Equal(repo.householdDates, []civil.Date{{Year: 2026, Month: 11, Day: 7}}) {
			t.Errorf("household advice dates = %v", repo.householdDates)
		}

		// ほかのメンバーが見ると、そのメンバーのまとめた助言になる（なければ空で、nil にしない）
		other, err := newTodayService(f, repo).List(t.Context(), f.editor, f.household, ptr("2026-11-07"))
		if err != nil {
			t.Fatal(err)
		}
		if other.HouseholdAdvice == nil || len(other.HouseholdAdvice) != 0 {
			t.Errorf("editor householdAdvice = %#v, want an empty slice", other.HouseholdAdvice)
		}
	})

	t.Run("日付の形式の誤りは 422", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		_, err := newTodayService(f, &fakeToday{}).List(t.Context(), f.viewer, f.household, ptr("11/5"))
		assertFields(t, err, map[string]string{"date": "invalid"})
	})

	t.Run("ほかの世帯は 404", func(t *testing.T) {
		t.Parallel()
		f := newHouseholdFixture()
		if _, err := newTodayService(f, &fakeToday{}).List(t.Context(), f.stranger, f.household, nil); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})
}

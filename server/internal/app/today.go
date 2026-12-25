package app

import (
	"context"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// TodayRepository は、今日やること一覧のデータの読み出し先である（実装は adapter/postgres）。
type TodayRepository interface {
	TimeZoneOf(ctx context.Context, householdID uuid.UUID) (string, error)
	// Due は、予定日が today 以前の、有効なタスク（アーカイブしていない植物のもの）を、予定日の古い順に返す。
	Due(ctx context.Context, householdID uuid.UUID, today civil.Date) ([]domain.TodayTask, error)
	// Next は、予定日が today より後の、直近の有効なタスクを返す。なければ ok が false になる。
	Next(ctx context.Context, householdID uuid.UUID, today civil.Date) (task domain.TodayTask, ok bool, err error)
	// TaskSuggestions は、タスクへの、today の時点で有効な「やらない方がよい」「条件つき」の提案を返す。
	TaskSuggestions(ctx context.Context, householdID uuid.UUID, taskIDs []uuid.UUID, today civil.Date) ([]domain.Suggestion, error)
	// Weather は、世帯の地点の、today の保存済みの予報を返す。地点または today の予報がなければ ok が false になる。
	// Stale は埋めない（現在時刻で決めるのはサービス）。天気の提供元には問い合わせない（weather-advice 要件9-2）。
	Weather(ctx context.Context, householdID uuid.UUID, today civil.Date) (weather domain.TodayWeather, ok bool, err error)
	// PlantAdvice は、タスクに結びつかない、today の時点で有効な未回答の提案を、植物名つきで返す（weather-advice 要件7-4）。
	PlantAdvice(ctx context.Context, householdID uuid.UUID, today civil.Date) ([]domain.PlantAdvice, error)
	// HouseholdAdvice は、today に有効な未回答のまとめた助言を、対象の植物つきで返す。アーカイブした植物と、
	// userID のメンバーが today まで非表示にしている植物を除き、植物が残らない助言は返さない（weather-advice 要件11-1・11-2）。
	HouseholdAdvice(ctx context.Context, householdID, userID uuid.UUID, today civil.Date) ([]domain.HouseholdAdvice, error)
}

// TodayService は、今日やること一覧を返す（要件9）。
type TodayService struct {
	repo  TodayRepository
	authz *Authorizer
	now   func() time.Time
}

// NewTodayService は、TodayService を作る。now は現在時刻を返す関数で、テストでは固定の時刻を渡す。
func NewTodayService(repo TodayRepository, authz *Authorizer, now func() time.Time) *TodayService {
	return &TodayService{repo: repo, authz: authz, now: now}
}

// List は、世帯の今日やること一覧を返す。閲覧者も見られる。
// 「今日」は、アプリが送った端末の日付（date）にする。省けば、世帯のタイムゾーンでの今日にする。
// 今日やることがなければ、直近の次の予定を添える（要件9-6）。
func (s *TodayService) List(ctx context.Context, userID, householdID uuid.UUID, date *string) (domain.TodayList, error) {
	if _, err := s.authz.Require(ctx, userID, householdID, domain.ActionRead); err != nil {
		return domain.TodayList{}, err
	}
	timeZone, err := s.repo.TimeZoneOf(ctx, householdID)
	if err != nil {
		return domain.TodayList{}, err
	}
	today, err := domain.TodayDate(date, domain.TodayIn(s.now(), timeZone))
	if err != nil {
		return domain.TodayList{}, err
	}

	due, err := s.repo.Due(ctx, householdID, today)
	if err != nil {
		return domain.TodayList{}, err
	}
	list := domain.TodayList{Date: today, Items: make([]domain.TodayItem, len(due))}
	// 今日の天気とタスクに結びつかない助言は、今日やることがない日にも添える（weather-advice 要件3・7-4）
	if err := s.addWeather(ctx, householdID, userID, today, &list); err != nil {
		return domain.TodayList{}, err
	}
	if len(due) == 0 {
		next, ok, err := s.repo.Next(ctx, householdID, today)
		if err != nil {
			return domain.TodayList{}, err
		}
		if ok {
			item := domain.NewTodayItem(next, today)
			list.Next = &item
		}
		return list, nil
	}

	taskIDs := make([]uuid.UUID, len(due))
	for i, t := range due {
		taskIDs[i] = t.Task.ID
	}
	suggestions, err := s.repo.TaskSuggestions(ctx, householdID, taskIDs, today)
	if err != nil {
		return domain.TodayList{}, err
	}
	byTask := map[uuid.UUID][]domain.Suggestion{}
	for _, sg := range suggestions {
		byTask[sg.TaskID] = append(byTask[sg.TaskID], sg)
	}
	for i, t := range due {
		list.Items[i] = domain.NewTodayItem(t, today)
		list.Items[i].Suggestions = byTask[t.Task.ID]
	}
	return list, nil
}

// addWeather は、今日の天気（保存済みの予報）と、タスクに結びつかない助言を一覧に添える。天気の提供元は呼ばない（weather-advice 要件9-2）。
// まとめた助言は、一覧を読むメンバー（userID）が非表示にした植物を除く（要件11-2）。
func (s *TodayService) addWeather(ctx context.Context, householdID, userID uuid.UUID, today civil.Date, list *domain.TodayList) error {
	weather, ok, err := s.repo.Weather(ctx, householdID, today)
	if err != nil {
		return err
	}
	if ok {
		weather.Stale = domain.ForecastStale(weather.FetchedAt, s.now())
		list.Weather = &weather
	}
	advice, err := s.repo.PlantAdvice(ctx, householdID, today)
	if err != nil {
		return err
	}
	list.PlantAdvice = append([]domain.PlantAdvice{}, advice...) // なければ空（nil にしない）
	grouped, err := s.repo.HouseholdAdvice(ctx, householdID, userID, today)
	if err != nil {
		return err
	}
	list.HouseholdAdvice = append([]domain.HouseholdAdvice{}, grouped...)
	return nil
}

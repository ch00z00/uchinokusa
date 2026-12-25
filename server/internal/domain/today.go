package domain

import (
	"strings"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

// TodayDate は、今日やること一覧の「今日」を決める。アプリが送った端末の日付を使い、省けば fallback（世帯のタイムゾーンでの今日）にする。
func TodayDate(s *string, fallback civil.Date) (civil.Date, error) {
	v := strings.TrimSpace(deref(s))
	if v == "" {
		return fallback, nil
	}
	d, err := civil.ParseDate(v)
	if err != nil || !d.IsValid() {
		return civil.Date{}, &ValidationError{Fields: map[string]string{"date": "invalid"}}
	}
	return d, nil
}

// TodayTask は、今日やること一覧に載せるタスクと、表示に使う植物・置き場所である。
type TodayTask struct {
	Task         CareTask
	PlantName    string
	LocationID   uuid.UUID // 置き場所が未設定なら uuid.Nil
	LocationName string
}

// TodayItem は、今日やること一覧の1件である（要件9-2〜9-4）。
type TodayItem struct {
	TodayTask
	OverdueDays int          // 予定日を過ぎた日数。今日が予定日なら 0
	Suggestions []Suggestion // タスクへの有効な「やらない方がよい」「条件つき」の提案
}

// NewTodayItem は、today の時点の項目を作る。予定日がまだ先なら、過ぎた日数は 0 にする。
func NewTodayItem(t TodayTask, today civil.Date) TodayItem {
	return TodayItem{TodayTask: t, OverdueDays: max(today.DaysSince(t.Task.NextDueOn), 0)}
}

// TodayList は、今日やること一覧である。
type TodayList struct {
	Date  civil.Date
	Items []TodayItem
	Next  *TodayItem // Items が空のときの、直近の次の予定（要件9-6）。予定がなければ nil
	// Weather は、天気に使っている地点の今日の天気（weather-advice 要件3）。地点または今日の予報がなければ nil
	Weather *TodayWeather
	// PlantAdvice は、タスクに結びつかない、今日有効な提案（weather-advice 要件7-4）。なければ空
	PlantAdvice []PlantAdvice
	// HouseholdAdvice は、規則ごとに世帯に1件にまとめた助言（weather-advice 要件11-1）。一覧を読むメンバーが非表示にした植物を除き、
	// 植物が残らない助言は含めない。なければ空
	HouseholdAdvice []HouseholdAdvice
}

// ForecastStaleAfter は、予報を古いとみなすまでの時間である。園芸の値ではなく表示の決まりなので、出典は要らない。
// 予報の取得は1日に4回（6時間ごと）なので、2回続けて失敗すると古いと出る（weather-advice の設計）。
const ForecastStaleAfter = 12 * time.Hour

// TodayWeather は、今日やること一覧に添える、保存済みの予報のうち今日の分である。
type TodayWeather struct {
	Label     string // 世帯の地域からつくった地名（Region.Label）
	Day       WeatherDay
	Provider  string
	FetchedAt time.Time
	Stale     bool // 取得から ForecastStaleAfter を過ぎている
}

// ForecastStale は、fetchedAt に取得した予報が、now の時点で古いかを返す。ちょうど ForecastStaleAfter はまだ古くない。
func ForecastStale(fetchedAt, now time.Time) bool {
	return now.Sub(fetchedAt) > ForecastStaleAfter
}

// HouseholdAdvice は、まとめた助言と、その対象の植物（1つ以上、名前の順）である。
type HouseholdAdvice struct {
	Suggestion Suggestion
	Plants     []AdvicePlant
}

// AdvicePlant は、まとめた助言の対象の植物である。
type AdvicePlant struct {
	ID   uuid.UUID
	Name string
}

// PlantAdvice は、タスクに結びつかない提案と、その対象の植物である。
type PlantAdvice struct {
	PlantID    uuid.UUID
	PlantName  string
	Suggestion Suggestion
}

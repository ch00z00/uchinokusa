package domain

import (
	"time"

	"cloud.google.com/go/civil"
)

// WinterSeason は、today を含む冬の期間の最初と最後の日を返す。today が冬の期間でなければ ok は false である。
// 北半球は12月1日〜2月の末日（気象庁「時に関する用語」の「冬：12月から２月までの期間。」）、南半球は6月1日〜8月31日
// （北半球の定義を半年ずらした暦の読み替えで、出典の値ではない）。weather-advice 要件10-1・10-2、docs/decisions/0042。
func WinterSeason(today civil.Date, h Hemisphere) (start, end civil.Date, ok bool) {
	if SeasonOf(today, h) != SeasonWinter {
		return civil.Date{}, civil.Date{}, false
	}
	if h == HemisphereSouth {
		return civil.Date{Year: today.Year, Month: time.June, Day: 1}, civil.Date{Year: today.Year, Month: time.August, Day: 31}, true
	}
	year := today.Year // 冬の始まりの年（1・2月なら前の年の12月から）
	if today.Month != time.December {
		year--
	}
	// 2月の末日は、3月1日の前の日（うるう年を暦に任せる）
	return civil.Date{Year: year, Month: time.December, Day: 1}, civil.Date{Year: year + 1, Month: time.March, Day: 1}.AddDays(-1), true
}

// WinterSeasonAt は、世帯のタイムゾーンでの now の日が、世帯の冬の期間かを返す（世帯の応答の winterSeason、要件11-6）。
func (h Household) WinterSeasonAt(now time.Time) bool {
	_, _, ok := WinterSeason(TodayIn(now, h.TimeZone), h.Hemisphere)
	return ok
}

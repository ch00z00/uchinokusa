package domain_test

import (
	"testing"
	"time"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

func TestWinterSeason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		today      string
		h          domain.Hemisphere
		start, end string // 空なら冬の期間ではない
	}{
		{"北半球の12月1日は冬の始まり", "2026-12-01", domain.HemisphereNorth, "2026-12-01", "2027-02-28"},
		{"北半球の1月は、前の年の12月からの冬", "2027-01-15", domain.HemisphereNorth, "2026-12-01", "2027-02-28"},
		{"北半球の2月の末日は冬の終わり", "2027-02-28", domain.HemisphereNorth, "2026-12-01", "2027-02-28"},
		{"うるう年は2月29日まで", "2028-02-29", domain.HemisphereNorth, "2027-12-01", "2028-02-29"},
		{"うるう年の12月の冬は、次の年の2月28日まで", "2027-12-31", domain.HemisphereNorth, "2027-12-01", "2028-02-29"},
		{"北半球の11月30日は冬ではない", "2026-11-30", domain.HemisphereNorth, "", ""},
		{"北半球の3月1日は冬ではない", "2027-03-01", domain.HemisphereNorth, "", ""},
		{"北半球の7月は冬ではない", "2026-07-15", domain.HemisphereNorth, "", ""},
		{"南半球の6月1日は冬の始まり", "2026-06-01", domain.HemisphereSouth, "2026-06-01", "2026-08-31"},
		{"南半球の8月31日は冬の終わり", "2026-08-31", domain.HemisphereSouth, "2026-06-01", "2026-08-31"},
		{"南半球の5月31日は冬ではない", "2026-05-31", domain.HemisphereSouth, "", ""},
		{"南半球の9月1日は冬ではない", "2026-09-01", domain.HemisphereSouth, "", ""},
		{"南半球の1月は冬ではない", "2027-01-15", domain.HemisphereSouth, "", ""},
		{"半球が未設定なら北半球として扱う", "2027-01-15", "", "2026-12-01", "2027-02-28"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			start, end, ok := domain.WinterSeason(date(t, tt.today), tt.h)
			if tt.start == "" {
				if ok {
					t.Errorf("WinterSeason() = %s〜%s, want not winter", start, end)
				}
				return
			}
			if !ok || start != date(t, tt.start) || end != date(t, tt.end) {
				t.Errorf("WinterSeason() = %s〜%s (ok %v), want %s〜%s", start, end, ok, tt.start, tt.end)
			}
		})
	}
}

// 世帯の応答の winterSeason は、世帯のタイムゾーンの今日で決める（日本時間の12月1日0時は、UTC ではまだ11月30日）。
func TestHousehold_WinterSeasonAt(t *testing.T) {
	t.Parallel()
	tokyo := domain.Household{TimeZone: "Asia/Tokyo", Hemisphere: domain.HemisphereNorth}
	dec1JST := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC) // 日本時間の 2026-12-01 00:00
	if !tokyo.WinterSeasonAt(dec1JST) {
		t.Error("Tokyo at 2026-12-01 00:00 JST: want winter")
	}
	if tokyo.WinterSeasonAt(dec1JST.Add(-time.Second)) {
		t.Error("Tokyo at 2026-11-30 23:59:59 JST: want not winter")
	}
	south := domain.Household{TimeZone: "Asia/Tokyo", Hemisphere: domain.HemisphereSouth}
	if south.WinterSeasonAt(dec1JST) || !south.WinterSeasonAt(time.Date(2026, 7, 1, 3, 0, 0, 0, time.UTC)) {
		t.Error("southern household: want winter only in June to August")
	}
}

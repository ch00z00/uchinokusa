package domain

import (
	"fmt"
	"math"
	"strings"
)

// 世帯の天気の地点と状態（weather-advice 要件1、設計の判断2）。
// 地点は、世帯の地域（都道府県・市区町村）から自動で引き、0.1度に丸めて持つ。

// GridPoint は、0.1度（約10km）に丸めた地点である。世帯の天気の地点であり、予報を保存するキーにもなる。
// 正確な位置を持たず、近くの世帯を同じ地点にまとめるために丸める。
type GridPoint struct {
	Lat float64 // -90.0〜90.0、0.1刻み
	Lon float64 // -180.0〜180.0、0.1刻み
}

// NewGridPoint は、提供元が返した緯度・経度を、0.1度に丸める。範囲の外・NaN・無限大ならエラーを返す。
func NewGridPoint(lat, lon float64) (GridPoint, error) {
	if !(lat >= -90 && lat <= 90) || !(lon >= -180 && lon <= 180) { // NaN は比べると常に false なので、ここで弾ける
		return GridPoint{}, fmt.Errorf("grid point out of range: %v, %v", lat, lon)
	}
	return GridPoint{Lat: roundTenth(lat), Lon: roundTenth(lon)}, nil
}

// roundTenth は、小数1桁に四捨五入する。-0 は 0 にする（同じ地点が、符号の違いで別の値にならないように）。
func roundTenth(v float64) float64 {
	r := math.Round(v*10) / 10
	if r == 0 {
		return 0
	}
	return r
}

// WeatherStatus は、世帯の地域から天気の地点が決まっているかである。
type WeatherStatus string

const (
	// WeatherActive は、地点が決まり、天気を使っている状態である。このときだけ地点がある。
	WeatherActive WeatherStatus = "active"
	// WeatherPending は、地域はそろっているが、地点をまだ引けていない状態である（あとで引き直す）。
	WeatherPending WeatherStatus = "pending"
	// WeatherPlaceNotFound は、地域の市区町村から地点が見つからない状態である。地域が変わるまで引き直さない。
	WeatherPlaceNotFound WeatherStatus = "place_not_found"
	// WeatherRegionIncomplete は、地域の都道府県または市区町村が未設定で、天気を使わない状態である。
	WeatherRegionIncomplete WeatherStatus = "region_incomplete"
)

// InitialWeatherStatus は、地域が決まった・変わった直後の、地点を引く前の状態を返す。
// そろっていれば引くのを待つ状態に、そろっていなければ天気を使わない状態にする。
func InitialWeatherStatus(r Region) WeatherStatus {
	if r.Complete() {
		return WeatherPending
	}
	return WeatherRegionIncomplete
}

// Label は、表示用の地名を返す（例：「東京都 世田谷区」）。未設定の項目は省く。
func (r Region) Label() string {
	parts := make([]string, 0, 2)
	for _, s := range []string{r.Prefecture, r.City} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " ")
}

// ApplyTo は、変更の内容を地域に当てはめた結果を返す。nil の項目は変えず、空文字は未設定に戻す。
// 地域が変わったかどうか（天気の地点を引き直すか）の判定に使う。
func (p HouseholdPatch) ApplyTo(r Region) Region {
	if p.Prefecture != nil {
		r.Prefecture = *p.Prefecture
	}
	if p.City != nil {
		r.City = *p.City
	}
	return r
}

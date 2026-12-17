package app

import (
	"context"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// WeatherProvider は、天気の提供元である（実装は adapter/openmeteo、開発とテストでは adapter/fakeweather）。
// 助言や保存の処理は、提供元を知らずに、この取り決めだけを使う（weather-advice 要件2-8）。
type WeatherProvider interface {
	// Name は、提供元の名前である。予報に記録する（要件2-6）。
	Name() string
	// Forecasts は、地点ごとの、今日から days 日分の日ごとの予報を返す。
	// 地点ごとに成否が分かれるので、取得できなかった地点は failed に入れる（前の予報を残し、次の定期実行でやり直す）。
	// err は、ctx が終わったときなど、続けられないときだけ返す。
	Forecasts(ctx context.Context, points []domain.GridPoint, days int) (got []domain.Forecast, failed []domain.GridPoint, err error)
	// ResolvePlace は、世帯の地域（都道府県・市区町村）から位置を引く。見つからなければ found が false。
	// 問い合わせられない（タイムアウト・429・5xx）ときは err を返す（世帯を pending のままにし、あとで引き直す）。
	// 地名のデータへの合わせ方は、提供元ごとに実装が持つ。
	ResolvePlace(ctx context.Context, region domain.Region) (point domain.GridPoint, found bool, err error)
}

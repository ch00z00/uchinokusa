// Package openmeteo は、Open-Meteo（https://open-meteo.com/）を天気の提供元として使う（weather-advice 要件2）。
// 予報（Forecast API）と、世帯の地域から位置を引く地名の検索（Geocoding API）を使う。
// API キーは要らない。送るのは、丸めた地点と、世帯の地域の名前（検索語）だけである。
package openmeteo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// ProviderName は、予報に記録する提供元の名前である。
const ProviderName = "open-meteo"

// Client は、Open-Meteo の API を呼ぶ。app.WeatherProvider を満たす。
type Client struct {
	// ForecastURL と GeocodingURL は、API の URL である（テストで差し替える）。
	ForecastURL  string
	GeocodingURL string
	// TimeZone は、日ごとの予報の日付を区切るタイムゾーンである。世帯のタイムゾーンは、いまは Asia/Tokyo だけである。
	TimeZone string
	client   *http.Client
	now      func() time.Time
}

// New は、クライアントを作る。client には、1回の問い合わせを打ち切るタイムアウト（10秒）を設定しておく。
func New(client *http.Client, now func() time.Time) *Client {
	return &Client{
		ForecastURL:  "https://api.open-meteo.com/v1/forecast",
		GeocodingURL: "https://geocoding-api.open-meteo.com/v1/search",
		TimeZone:     "Asia/Tokyo",
		client:       client,
		now:          now,
	}
}

func (c *Client) Name() string { return ProviderName }

// get は、GET で問い合わせ、2xx の応答の本文を返す。
// 429（利用回数の上限）・5xx・それ以外の失敗は、その場ではやり直さず、エラーにする（呼び出し元が、次の機会にやり直す）。
func (c *Client) get(ctx context.Context, base string, q url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("openmeteo: new request: %w", err)
	}
	res, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openmeteo: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("openmeteo: read body: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		// 本文は {"error":true,"reason":"..."} の形。理由をログに残せるように、短く切って含める
		return nil, fmt.Errorf("openmeteo: status %d: %s", res.StatusCode, truncate(body, 200))
	}
	return body, nil
}

func truncate(b []byte, n int) []byte {
	b = bytes.TrimSpace(b)
	if len(b) > n {
		return b[:n]
	}
	return b
}

// decode は、本文を JSON として読む。
func decode(body []byte, out any) error {
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("openmeteo: decode: %w", err)
	}
	return nil
}

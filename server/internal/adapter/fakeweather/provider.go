// Package fakeweather は、決まった位置と予報を返す天気の提供元である。
// ローカルの開発と E2E テストで、外部の API を呼ばずに天気の機能を動かすために使う（WEATHER_PROVIDER=fake）。
package fakeweather

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// ProviderName は、予報に記録する提供元の名前である。
const ProviderName = "fake"

const (
	// NotFoundCity は、位置が見つからない市区町村の名前である（天気の状態が place_not_found になるのを確かめる）。
	NotFoundCity = "みつからない市"
	// UnavailableCity は、提供元に問い合わせられない市区町村の名前である（天気の状態が pending のままになるのを確かめる）。
	UnavailableCity = "つながらない市"
	// HotCity は、暑い日の予報になる市区町村の名前である（屋外の植物に暑さの助言が出るのを、E2E で確かめる）。
	// 位置は HotPoint になり、その地点の予報は、最高気温が HotMaxC の日になる。
	HotCity = "あつい市"
)

// HotMaxC は、HotPoint の予報の最高気温である。暑さの助言のしきい値（advisor.DefaultWeatherRules.HeatC、35℃）を超える。
const HotMaxC = 36.0

// Point は、そろった地域に返す位置である（東京）。
var Point = domain.GridPoint{Lat: 35.7, Lon: 139.7}

// HotPoint は、HotCity に返す位置である（どの実在の地点でもない、海の上の地点）。
var HotPoint = domain.GridPoint{Lat: 25.0, Lon: 135.0}

// ErrUnavailable は、UnavailableCity のときに返すエラーである。
var ErrUnavailable = errors.New("fakeweather: unavailable")

var tokyo = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		panic(err)
	}
	return loc
}()

// Provider は、app.WeatherProvider を満たす。
type Provider struct {
	now func() time.Time
}

func New(now func() time.Time) *Provider { return &Provider{now: now} }

func (p *Provider) Name() string { return ProviderName }

// ResolvePlace は、地域がそろっていれば Point を返す。NotFoundCity と UnavailableCity は、それぞれ見つからない・問い合わせられないにする。
func (p *Provider) ResolvePlace(_ context.Context, region domain.Region) (domain.GridPoint, bool, error) {
	switch {
	case !region.Complete(), region.City == NotFoundCity:
		return domain.GridPoint{}, false, nil
	case region.City == UnavailableCity:
		return domain.GridPoint{}, false, ErrUnavailable
	case region.City == HotCity:
		return HotPoint, true, nil
	}
	return Point, true, nil
}

// Forecasts は、日本時間の今日から days 日分の決まった予報を返す。ふつうは穏やかな晴れで、HotPoint だけは暑い晴れ（最高気温 HotMaxC）にする。
func (p *Provider) Forecasts(_ context.Context, points []domain.GridPoint, days int) ([]domain.Forecast, []domain.GridPoint, error) {
	now := p.now()
	today := civil.DateOf(now.In(tokyo))
	var out []domain.Forecast
	for _, pt := range points {
		f := domain.Forecast{Point: pt, Provider: ProviderName, FetchedAt: now}
		maxC, minC := 18.0, 10.0
		if pt == HotPoint {
			maxC, minC = HotMaxC, 27.0
		}
		for i := range days {
			f.Days = append(f.Days, domain.WeatherDay{
				Date:                today.AddDays(i),
				WeatherCode:         ptr(1), // ほぼ晴れ
				TempMaxC:            ptr(maxC),
				TempMinC:            ptr(minC),
				PrecipitationMM:     ptr(0.0),
				PrecipProbabilityPc: ptr(10),
				HumidityMeanPc:      ptr(60),
				HumidityMinPc:       ptr(45),
				UVIndexMax:          ptr(3.0),
				ShortwaveSumMJ:      ptr(10.0),
				SunshineHours:       ptr(6.0),
				WindMaxMS:           ptr(3.0),
				GustMaxMS:           ptr(6.0),
			})
		}
		out = append(out, f)
	}
	return out, nil, nil
}

func ptr[T any](v T) *T { return &v }

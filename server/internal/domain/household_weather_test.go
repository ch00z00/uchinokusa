package domain_test

import (
	"math"
	"testing"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

func TestNewGridPoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		lat, lon float64
		want     domain.GridPoint
		wantErr  bool
	}{
		{name: "0.1度に丸める（世田谷）", lat: 35.64188, lon: 139.64716, want: domain.GridPoint{Lat: 35.6, Lon: 139.6}},
		{name: "四捨五入で上がる", lat: 43.06667, lon: 141.35001, want: domain.GridPoint{Lat: 43.1, Lon: 141.4}},
		{name: "負の値（南半球・西経）", lat: -33.86785, lon: -70.64827, want: domain.GridPoint{Lat: -33.9, Lon: -70.6}},
		{name: "0 のまわりは -0 にしない", lat: -0.04, lon: -0.01, want: domain.GridPoint{Lat: 0, Lon: 0}},
		{name: "範囲の端", lat: 90, lon: -180, want: domain.GridPoint{Lat: 90, Lon: -180}},
		{name: "丸めて端に収まる", lat: 89.96, lon: 179.97, want: domain.GridPoint{Lat: 90, Lon: 180}},
		{name: "緯度が範囲の外", lat: 90.1, lon: 0, wantErr: true},
		{name: "経度が範囲の外", lat: 0, lon: -180.1, wantErr: true},
		{name: "NaN", lat: math.NaN(), lon: 0, wantErr: true},
		{name: "無限大", lat: 0, lon: math.Inf(1), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := domain.NewGridPoint(tt.lat, tt.lon)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("NewGridPoint(%v, %v) = %+v, want error", tt.lat, tt.lon, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewGridPoint(%v, %v): %v", tt.lat, tt.lon, err)
			}
			if got != tt.want {
				t.Errorf("NewGridPoint(%v, %v) = %+v, want %+v", tt.lat, tt.lon, got, tt.want)
			}
			// -0 は、同じ地点を別のキーとして扱う原因になるので、符号まで確かめる
			if math.Signbit(got.Lat) != math.Signbit(tt.want.Lat) || math.Signbit(got.Lon) != math.Signbit(tt.want.Lon) {
				t.Errorf("sign of %+v differs from %+v", got, tt.want)
			}
		})
	}
}

func TestRegionLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		region domain.Region
		want   string
	}{
		{domain.Region{Prefecture: "東京都", City: "世田谷区"}, "東京都 世田谷区"},
		{domain.Region{Prefecture: "東京都"}, "東京都"},
		{domain.Region{City: "世田谷区"}, "世田谷区"},
		{domain.Region{}, ""},
	}
	for _, tt := range tests {
		if got := tt.region.Label(); got != tt.want {
			t.Errorf("%+v.Label() = %q, want %q", tt.region, got, tt.want)
		}
	}
}

func TestInitialWeatherStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		region domain.Region
		want   domain.WeatherStatus
	}{
		{"そろっていれば、地点を引くのを待つ", domain.Region{Prefecture: "東京都", City: "世田谷区"}, domain.WeatherPending},
		{"都道府県だけ", domain.Region{Prefecture: "東京都"}, domain.WeatherRegionIncomplete},
		{"市区町村だけ（同じ名前が別の都道府県にあるので引かない）", domain.Region{City: "府中市"}, domain.WeatherRegionIncomplete},
		{"未設定", domain.Region{}, domain.WeatherRegionIncomplete},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := domain.InitialWeatherStatus(tt.region); got != tt.want {
				t.Errorf("InitialWeatherStatus(%+v) = %q, want %q", tt.region, got, tt.want)
			}
		})
	}
}

func TestHouseholdPatchApplyTo(t *testing.T) {
	t.Parallel()

	current := domain.Region{Prefecture: "東京都", City: "世田谷区"}
	tests := []struct {
		name  string
		patch domain.HouseholdPatch
		want  domain.Region
	}{
		{"地域を送らなければ変わらない（名前だけの変更）", domain.HouseholdPatch{Name: ptr("わが家")}, current},
		{"市区町村だけ変える", domain.HouseholdPatch{City: ptr("府中市")}, domain.Region{Prefecture: "東京都", City: "府中市"}},
		{"都道府県だけ変える", domain.HouseholdPatch{Prefecture: ptr("神奈川県")}, domain.Region{Prefecture: "神奈川県", City: "世田谷区"}},
		{"空文字は未設定に戻す", domain.HouseholdPatch{City: ptr("")}, domain.Region{Prefecture: "東京都"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.patch.ApplyTo(current); got != tt.want {
				t.Errorf("ApplyTo = %+v, want %+v", got, tt.want)
			}
		})
	}
}

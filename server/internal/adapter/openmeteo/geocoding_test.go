package openmeteo_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// geocodingServer は、testdata/geocoding.json の応答を検索語ごとに返すサーバーである。
// 載っていない検索語には、Open-Meteo と同じく results のない応答を返す。問い合わせた検索語を記録する。
type geocodingServer struct {
	*httptest.Server
	mu    sync.Mutex
	names []string
}

func newGeocodingServer(t *testing.T, results map[string][]map[string]any) *geocodingServer {
	t.Helper()
	if results == nil {
		b, err := os.ReadFile("testdata/geocoding.json")
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, &results); err != nil {
			t.Fatal(err)
		}
	}
	s := &geocodingServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/v1/search" || q.Get("count") != "20" || q.Get("language") != "ja" || q.Get("countryCode") != "JP" {
			t.Errorf("unexpected request %s", r.URL)
		}
		name := q.Get("name")
		s.mu.Lock()
		s.names = append(s.names, name)
		s.mu.Unlock()
		rs, ok := results[name]
		if !ok {
			fmt.Fprint(w, `{"generationtime_ms":0.17}`)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"results": rs})
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *geocodingServer) queried() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.names)
}

// 2026-12-16〜17 に実際の応答で確かめた例（設計書の「確かめた例」）。
func TestResolvePlaceVerifiedExamples(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		region      domain.Region
		wantLat     float64 // 選ばれる候補の、丸める前の座標
		wantLon     float64
		wantQueries []string
	}{
		{"そのままで見つかる市", domain.Region{Prefecture: "東京都", City: "町田市"}, 35.54028, 139.45084, []string{"町田市"}},
		{"政令指定都市", domain.Region{Prefecture: "北海道", City: "札幌市"}, 43.06667, 141.35, []string{"札幌市"}},
		{"「区」を除く（公園は選ばない）", domain.Region{Prefecture: "東京都", City: "世田谷区"}, 35.64188, 139.64716, []string{"世田谷区", "世田谷"}},
		{"「市」を除き、都道府県で絞る", domain.Region{Prefecture: "東京都", City: "府中市"}, 35.67452, 139.48216, []string{"府中市", "府中"}},
		{"同じ名前の市がほかの道にある", domain.Region{Prefecture: "福島県", City: "伊達市"}, 37.81667, 140.5, []string{"伊達市", "伊達"}},
		{"北海道の伊達市", domain.Region{Prefecture: "北海道", City: "伊達市"}, 42.46806, 140.86806, []string{"伊達市"}},
		{"「町」を除き、名前で合う（admin2 は郡）", domain.Region{Prefecture: "長野県", City: "軽井沢町"}, 36.35, 138.63333, []string{"軽井沢町", "軽井沢"}},
		{"政令指定都市の区は市で引く", domain.Region{Prefecture: "神奈川県", City: "横浜市港北区"}, 35.43333, 139.65, []string{"横浜市港北区", "横浜市港北", "横浜市"}},
		{"ほかの県に同じ名前が多い", domain.Region{Prefecture: "神奈川県", City: "大和市"}, 35.47276, 139.451, []string{"大和市", "大和"}},
		{"前後の空白", domain.Region{Prefecture: "沖縄県", City: " 那覇市 "}, 26.213, 127.67851, []string{"那覇市"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newGeocodingServer(t, nil)
			got, found, err := newClient(srv.Server, time.Second).ResolvePlace(t.Context(), tt.region)
			if err != nil || !found {
				t.Fatalf("ResolvePlace(%v) = %v, found=%v, err=%v", tt.region, got, found, err)
			}
			if want := point(t, tt.wantLat, tt.wantLon); got != want {
				t.Errorf("ResolvePlace(%v) = %v, want %v", tt.region, got, want)
			}
			if q := srv.queried(); !slices.Equal(q, tt.wantQueries) {
				t.Errorf("queries = %q, want %q", q, tt.wantQueries)
			}
		})
	}
}

func TestResolvePlaceNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		region      domain.Region
		wantQueries []string
	}{
		{"どこにもない", domain.Region{Prefecture: "東京都", City: "存在しない市"}, []string{"存在しない市", "存在しない"}},
		// 「府中」は東京都・千葉県・茨城県にしかない
		{"ほかの都道府県にしかない", domain.Region{Prefecture: "大阪府", City: "府中市"}, []string{"府中市", "府中"}},
		// 先頭の「市」で切らない（「市」だけで引かない）
		{"先頭が「市」", domain.Region{Prefecture: "千葉県", City: "市川市"}, []string{"市川市", "市川"}},
		// 除いて1文字になる名前は引かない
		{"1文字の名前", domain.Region{Prefecture: "東京都", City: "港区"}, []string{"港区"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newGeocodingServer(t, nil)
			got, found, err := newClient(srv.Server, time.Second).ResolvePlace(t.Context(), tt.region)
			if err != nil || found {
				t.Fatalf("ResolvePlace(%v) = %v, found=%v, err=%v, want not found", tt.region, got, found, err)
			}
			if q := srv.queried(); !slices.Equal(q, tt.wantQueries) {
				t.Errorf("queries = %q, want %q", q, tt.wantQueries)
			}
		})
	}
}

// 候補の選び方：人の住む場所だけ → admin2 の一致 → 行政の中心 → 人口の順。規則ごとに、その規則がないと別の候補が選ばれる例にする。
func TestResolvePlaceRanking(t *testing.T) {
	t.Parallel()
	candidate := func(name, code, admin1, admin2 string, pop int, lat float64) map[string]any {
		return map[string]any{"name": name, "feature_code": code, "admin1": admin1, "admin2": admin2,
			"population": pop, "latitude": lat, "longitude": 139.0}
	}
	tests := []struct {
		name       string
		candidates []map[string]any
		wantLat    float64
	}{
		{"人の住む場所でない候補（公園）は使わない", []map[string]any{
			candidate("テスト市公園", "PRK", "東京都", "テスト市", 9000000, 30.0),
			candidate("テスト市本町", "PPLX", "東京都", "テスト市", 100, 31.0),
		}, 31.0},
		{"都道府県が違う候補は使わない", []map[string]any{
			candidate("テスト市", "PPLA", "神奈川県", "テスト市", 9000000, 30.0),
			candidate("テスト市本町", "PPLX", "東京都", "テスト市", 100, 31.0),
		}, 31.0},
		{"admin2 で合う候補を、名前だけで合う候補より先にする", []map[string]any{
			candidate("テスト市", "PPLA", "東京都", "べつの郡", 9000000, 30.0),
			candidate("テスト市本町", "PPLX", "東京都", "テスト市", 100, 31.0),
		}, 31.0},
		{"同じなら行政の中心を先にする", []map[string]any{
			candidate("テスト市本町", "PPLX", "東京都", "テスト市", 9000000, 30.0),
			candidate("テスト市役所前", "PPLA2", "東京都", "テスト市", 100, 31.0),
		}, 31.0},
		{"同じなら人口の多いほうにする", []map[string]any{
			candidate("テスト市本町", "PPLX", "東京都", "テスト市", 100, 30.0),
			candidate("テスト市中町", "PPL", "東京都", "テスト市", 9000, 31.0),
		}, 31.0},
		{"どれも合わない", []map[string]any{
			candidate("無関係", "PPLA", "東京都", "べつの市", 9000000, 30.0),
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := newGeocodingServer(t, map[string][]map[string]any{"テスト市": tt.candidates})
			got, found, err := newClient(srv.Server, time.Second).ResolvePlace(t.Context(), domain.Region{Prefecture: "東京都", City: "テスト市"})
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantLat == 0 {
				if found {
					t.Errorf("ResolvePlace() = %v, want not found", got)
				}
				return
			}
			if want := point(t, tt.wantLat, 139.0); !found || got != want {
				t.Errorf("ResolvePlace() = %v, found=%v, want %v", got, found, want)
			}
		})
	}
}

func TestResolvePlaceIncompleteRegion(t *testing.T) {
	t.Parallel()
	srv := newGeocodingServer(t, nil)
	for _, r := range []domain.Region{{Prefecture: "東京都"}, {City: "町田市"}, {}, {Prefecture: "東京都", City: "  "}} {
		_, found, err := newClient(srv.Server, time.Second).ResolvePlace(t.Context(), r)
		if err != nil || found {
			t.Errorf("ResolvePlace(%v) found=%v err=%v, want not found", r, found, err)
		}
	}
	if q := srv.queried(); len(q) != 0 {
		t.Errorf("queries = %q, want none", q)
	}
}

// 問い合わせられないときは、見つからないと区別して err を返す（世帯は pending のままにして、あとで引き直す）。
func TestResolvePlaceFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"429", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }},
		{"502", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }},
		{"JSON でない", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `<html>`) }},
		{"タイムアウト", func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			_, found, err := newClient(srv, 100*time.Millisecond).ResolvePlace(t.Context(), domain.Region{Prefecture: "東京都", City: "世田谷区"})
			if err == nil || found {
				t.Errorf("found=%v err=%v, want error", found, err)
			}
		})
	}
}

// 2つめの検索語で失敗したら、見つからないではなく err にする（見つからないと決めつけない）。
func TestResolvePlaceFailureOnLaterQuery(t *testing.T) {
	t.Parallel()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			fmt.Fprint(w, `{}`)
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	_, found, err := newClient(srv, time.Second).ResolvePlace(t.Context(), domain.Region{Prefecture: "東京都", City: "世田谷区"})
	if err == nil || found {
		t.Errorf("found=%v err=%v, want error", found, err)
	}
}

func TestName(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if got := newClient(srv, time.Second).Name(); got != "open-meteo" {
		t.Errorf("Name() = %q", got)
	}
}

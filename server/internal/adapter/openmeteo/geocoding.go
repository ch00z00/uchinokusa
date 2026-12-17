package openmeteo

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// place は、地名の検索の候補である（データは GeoNames にもとづく）。
type place struct {
	Name        string  `json:"name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	FeatureCode string  `json:"feature_code"`
	Admin1      string  `json:"admin1"` // 都道府県（「東京都」のように接尾辞つき）
	Admin2      string  `json:"admin2"` // 市区町村・郡
	Population  int     `json:"population"`
}

// searchQuery は、1回の検索の検索語と、admin2 で合わせる名前である。
type searchQuery struct {
	name   string
	admin2 string
}

// ResolvePlace は、世帯の地域から位置を引く。合わせ方の規則は設計書（openmeteo の「合わせ方の規則」）のとおりで、
// 2026-12-16〜17 に実際の応答で確かめた：
//  1. admin1 が世帯の都道府県と一致し、人の住む場所（feature_code が PPL で始まる）である候補だけを使う
//     （「世田谷」の検索で、同じ区の「世田谷公園」も返るため）
//  2. 検索語を searchQueries の順に試し、合う候補が見つかったところで止める
//  3. 合う候補は、name が検索語と一致するか、admin2 が合わせる名前と一致するもの。
//     admin2 で一致するもの → 行政の中心 → 人口の多いもの、の順に選ぶ
//
// 地域がそろっていなければ、問い合わせずに found=false を返す。問い合わせられなければ err を返す。
func (c *Client) ResolvePlace(ctx context.Context, region domain.Region) (domain.GridPoint, bool, error) {
	pref := strings.TrimSpace(region.Prefecture)
	city := strings.TrimSpace(region.City)
	if pref == "" || city == "" {
		return domain.GridPoint{}, false, nil
	}
	for _, q := range searchQueries(city) {
		candidates, err := c.search(ctx, q.name)
		if err != nil {
			return domain.GridPoint{}, false, err
		}
		if best, ok := choose(candidates, pref, q); ok {
			p, err := domain.NewGridPoint(best.Latitude, best.Longitude)
			if err != nil {
				return domain.GridPoint{}, false, err
			}
			return p, true, nil
		}
	}
	return domain.GridPoint{}, false, nil
}

// searchQueries は、市区町村の書き方の違いを吸収する検索語を、試す順に返す。
// Open-Meteo の地名の検索は「世田谷区」「府中市」のような接尾辞つきの名前では見つからないことが多いため。
//
//	(i)   そのまま（「町田市」「札幌市」）
//	(ii)  末尾の「市・区・町・村」を除いた名前。残りが2文字以上のとき（「世田谷区」→「世田谷」。「港区」→「港」は引かない）
//	(iii) 2文字めより後に「市」があれば、「市」までの名前（政令指定都市の区。「横浜市港北区」→「横浜市」、admin2 も「横浜市」で合わせる）
func searchQueries(city string) []searchQuery {
	qs := []searchQuery{{name: city, admin2: city}}
	add := func(q searchQuery) {
		if !slices.ContainsFunc(qs, func(x searchQuery) bool { return x.name == q.name }) {
			qs = append(qs, q)
		}
	}
	r := []rune(city)
	if n := len(r); n >= 3 && strings.ContainsRune("市区町村", r[n-1]) {
		add(searchQuery{name: string(r[:n-1]), admin2: city})
	}
	// 末尾を除いた中で、最後の「市」（先頭の「市」は名前の一部なので使わない。「市川市」）
	for i := len(r) - 2; i >= 1; i-- {
		if r[i] == '市' {
			add(searchQuery{name: string(r[:i+1]), admin2: string(r[:i+1])})
			break
		}
	}
	return qs
}

// choose は、候補から、世帯の都道府県と検索に合うものを1つ選ぶ。
func choose(candidates []place, pref string, q searchQuery) (place, bool) {
	var matched []place
	for _, p := range candidates {
		if p.Admin1 != pref || !strings.HasPrefix(p.FeatureCode, "PPL") {
			continue
		}
		if p.Name == q.name || p.Admin2 == q.admin2 {
			matched = append(matched, p)
		}
	}
	if len(matched) == 0 {
		return place{}, false
	}
	slices.SortStableFunc(matched, func(a, b place) int {
		return cmp.Or(
			-cmp.Compare(rank(a.Admin2 == q.admin2), rank(b.Admin2 == q.admin2)),
			-cmp.Compare(rank(isAdminSeat(a.FeatureCode)), rank(isAdminSeat(b.FeatureCode))),
			-cmp.Compare(a.Population, b.Population),
		)
	})
	return matched[0], true
}

func rank(b bool) int {
	if b {
		return 1
	}
	return 0
}

// isAdminSeat は、行政の中心（都道府県庁・市区町村役場などの所在地、首都）かを返す。
func isAdminSeat(featureCode string) bool {
	switch featureCode {
	case "PPLA", "PPLA2", "PPLA3", "PPLC":
		return true
	}
	return false
}

// search は、地名を検索する。結果がなければ空を返す。
func (c *Client) search(ctx context.Context, name string) ([]place, error) {
	body, err := c.get(ctx, c.GeocodingURL, url.Values{
		"name":        {name},
		"count":       {"20"},
		"language":    {"ja"},
		"countryCode": {"JP"},
	})
	if err != nil {
		return nil, err
	}
	var res struct {
		Results []place `json:"results"`
	}
	if err := decode(body, &res); err != nil {
		return nil, err
	}
	return res.Results, nil
}

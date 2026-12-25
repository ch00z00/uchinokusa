package advisor

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// しきい値の単位。規則ごとに使える単位が決まっている（Validate で確かめる）。
const (
	UnitMM      = "mm"
	UnitPercent = "%"
	UnitCelsius = "℃"
	UnitMS      = "m/s"
	UnitUVIndex = "UV index"
	UnitMJPerM2 = "MJ/m²"
)

// Threshold は、園芸の値である。Sources が空の値は使わない（要件8-2）。
type Threshold struct {
	Value   float64
	Unit    string   // UnitMM などの定数
	Sources []Source // 出典
	Note    string   // 値をどう読み取ったか
}

// Source は、園芸の値の出典である。
type Source struct {
	Title     string
	URL       string
	CheckedOn civil.Date // 確かめた日
}

// WeatherRules は、天気の助言の規則ごとのしきい値である（設計の WeatherRules、要件8-1・8-3）。
// nil の規則は使わない。値は出典を調べて決め、出典と読み取り方を docs/decisions に残す。AI の知識では決めない。
type WeatherRules struct {
	RainSkipMM      *Threshold                          // 屋外の水やりを不要とする日の降水量
	RainMaybeProbPc *Threshold                          // 雨の可能性があるとする降水確率
	HumidityHighPc  map[domain.WaterTendency]*Threshold // 土が乾きにくいとする湿度（"" は傾向によらない値）
	HumidityLowPc   map[domain.WaterTendency]*Threshold // 土が乾きやすいとする湿度（"" は傾向によらない値）
	StrongSun       *Threshold                          // 葉焼けに注意する日差しの強さ（UV 指数または日射量）
	ColdOutdoorC    *Threshold                          // 屋外の植物を室内に取り込む最低気温（これを下回ったら。0042）
	WindowColdC     *Threshold                          // 窓際が冷え込むとする外の最低気温
	HeatC           *Threshold                          // 屋外で暑さに注意する最高気温（これを超えたら）
	WindMS          *Threshold                          // 屋外で風に注意する最大の風速（平均風速。これ以上なら）
}

// weatherRulesCheckedOn は、docs/decisions/0041 の出典を確かめた日である。
var weatherRulesCheckedOn = civil.Date{Year: 2026, Month: 12, Day: 17}

// coldRuleCheckedOn は、docs/decisions/0042 の寒さの出典を、ページの本文で確かめた日である。
var coldRuleCheckedOn = civil.Date{Year: 2026, Month: 12, Day: 22}

// DefaultWeatherRules は、出典を調べて決めた値である（docs/decisions/0041・0042）。
// 数値の出典が見つかったのは屋外の寒さ・暑さ・風だけで、ほかの規則は nil のまま出さない。値を足すときは、判断の記録を新しく足す。
var DefaultWeatherRules = WeatherRules{
	HeatC: &Threshold{
		Value: 35,
		Unit:  UnitCelsius,
		Sources: []Source{
			{Title: "サントリーの園芸の情報のページ", URL: "https://www.suntory.co.jp/flower/asuhana/93.html", CheckedOn: weatherRulesCheckedOn},
			{Title: "サカタのタネ 2024年5月の園芸のアンケートの資料", URL: "https://sakata-netshop.com/email/2024/20240531engeicghosa/20240531engeihot2.pdf", CheckedOn: weatherRulesCheckedOn},
		},
		Note: "「気温が35℃を超えるような日が続くと…トラブルが起こりやすく」（サントリー）の 35℃。「超える」なので、最高気温が 35℃ を超えたら出す。" +
			"行動は「鉢栽培の場合は日かげに移動する」（サカタのタネ）。検索結果の要約の引用で、ページでは確かめていない",
	},
	ColdOutdoorC: &Threshold{
		Value: 10,
		Unit:  UnitCelsius,
		Sources: []Source{
			{Title: "Iowa State University Extension and Outreach「How and when do I bring my houseplants back indoors for the winter?」",
				URL: "https://yardandgarden.extension.iastate.edu/faq/how-and-when-do-i-bring-my-houseplants-back-indoors-winter", CheckedOn: coldRuleCheckedOn},
			{Title: "University of Illinois Extension「Take your houseplants on a summer vacation to the patio」",
				URL: "https://extension.illinois.edu/blogs/flowers-fruits-and-frass/2025-05-30-take-your-houseplants-summer-vacationto-patio", CheckedOn: coldRuleCheckedOn},
		},
		Note: "「Houseplants should be moved back indoors once nighttime temperatures drop below 50°F.」（Illinois）と" +
			"「When nighttime temperatures start to dip consistently to around 50°F, it's time to bring plants back indoors.」（Iowa State）の 50°F（10.0℃）。" +
			"「下回ったら」なので、今日の最低気温が 10℃ 未満なら出す。観葉植物についての文なので、冬は室内で管理する種類だけに出す。ページの本文で確かめた",
	},
	WindMS: &Threshold{
		Value: 15,
		Unit:  UnitMS,
		Sources: []Source{
			{Title: "気象庁 風の強さと吹き方（予報用語）", URL: "https://www.jma.go.jp/jma/kishou/know/yougo_hp/kaze.html", CheckedOn: weatherRulesCheckedOn},
			{Title: "東京消防庁 強風・暴風にご注意ください", URL: "https://www.tfd.metro.tokyo.lg.jp/lfe/topics/season/kaze/index.html", CheckedOn: weatherRulesCheckedOn},
		},
		Note: "「強風や突風が予想されるときは、ベランダの植木鉢…室内に取り込んでおく」（東京消防庁）の「強風」を、" +
			"気象庁の予報用語の「強い風」（平均風速 15〜20 m/s 未満）の下限と読む。気象庁の区分は平均風速なので、瞬間風速ではなく最大の風速と比べる。" +
			"植木鉢が倒れる風速を示した出典はない。検索結果の要約の引用で、ページでは確かめていない",
	},
}

// valueRange は、単位として成り立つ値の範囲である。園芸の判断ではなく、入力の誤りを見つけるためのもの。
type valueRange struct{ min, max float64 }

var (
	nonNegative  = valueRange{0, math.Inf(1)}
	percentRange = valueRange{0, 100}
	airTempRange = valueRange{-50, 60} // 地上の気温として、ありえる範囲
)

// ruleSpec は、1つの規則のしきい値と、使える単位・値の範囲である。
type ruleSpec struct {
	name  string
	th    *Threshold
	units []string
	rng   valueRange
}

// Validate は、出典のない値・単位の誤り・ありえない値を見つける。見つかった問題はすべて返す。起動時とテストで確かめる。
func (r WeatherRules) Validate() error {
	specs := []ruleSpec{
		{"rain_skip_mm", r.RainSkipMM, []string{UnitMM}, nonNegative},
		{"rain_maybe_prob_pc", r.RainMaybeProbPc, []string{UnitPercent}, percentRange},
		{"strong_sun", r.StrongSun, []string{UnitUVIndex, UnitMJPerM2}, nonNegative},
		{"cold_outdoor_c", r.ColdOutdoorC, []string{UnitCelsius}, airTempRange},
		{"window_cold_c", r.WindowColdC, []string{UnitCelsius}, airTempRange},
		{"heat_c", r.HeatC, []string{UnitCelsius}, airTempRange},
		{"wind_ms", r.WindMS, []string{UnitMS}, nonNegative},
	}
	var errs []error
	for _, m := range []struct {
		name string
		ths  map[domain.WaterTendency]*Threshold
	}{{"humidity_high_pc", r.HumidityHighPc}, {"humidity_low_pc", r.HumidityLowPc}} {
		for _, k := range slices.Sorted(maps.Keys(m.ths)) { // エラーの順を決めるため、鍵の順に見る
			name := fmt.Sprintf("%s[%s]", m.name, k)
			switch {
			case !knownTendency(k):
				errs = append(errs, fmt.Errorf("%s: unknown water tendency", name))
			case m.ths[k] == nil:
				errs = append(errs, fmt.Errorf("%s: nil threshold (remove the entry instead)", name))
			default:
				specs = append(specs, ruleSpec{name, m.ths[k], []string{UnitPercent}, percentRange})
			}
		}
	}
	for _, s := range specs {
		if s.th != nil {
			errs = append(errs, s.validate()...)
		}
	}
	return errors.Join(errs...)
}

// knownTendency は、湿度のしきい値の鍵に使える水やりの傾向かを返す。"" は傾向によらない値である。
func knownTendency(t domain.WaterTendency) bool {
	return t == "" || t == domain.WaterLess || t == domain.WaterModerate || t == domain.WaterMore
}

func (s ruleSpec) validate() []error {
	var errs []error
	add := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", s.name, fmt.Sprintf(format, args...)))
	}
	th := s.th
	if len(th.Sources) == 0 {
		add("no source")
	}
	for i, src := range th.Sources {
		if !strings.HasPrefix(src.URL, "https://") {
			add("sources[%d].url %q must start with https://", i, src.URL)
		}
		if strings.TrimSpace(src.Title) == "" {
			add("sources[%d].title is required", i)
		}
		if !src.CheckedOn.IsValid() {
			add("sources[%d].checked_on is required", i)
		}
	}
	if strings.TrimSpace(th.Note) == "" {
		add("note is required")
	}
	if !slices.Contains(s.units, th.Unit) {
		add("unit %q must be one of %q", th.Unit, s.units)
	}
	if math.IsNaN(th.Value) || th.Value < s.rng.min || th.Value > s.rng.max || math.IsInf(th.Value, 0) {
		add("value %v is out of range [%v, %v]", th.Value, s.rng.min, s.rng.max)
	}
	return errs
}

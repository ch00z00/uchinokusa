package advisor_test

import (
	"math"
	"strings"
	"testing"

	"cloud.google.com/go/civil"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// threshold は、出典のそろった、テスト用のしきい値を返す。値は仮のもので、本番の値ではない。
func threshold(v float64, unit string) *advisor.Threshold {
	return &advisor.Threshold{
		Value: v,
		Unit:  unit,
		Sources: []advisor.Source{{
			Title:     "テスト用の出典",
			URL:       "https://example.com/source",
			CheckedOn: civil.Date{Year: 2026, Month: 12, Day: 17},
		}},
		Note: "テスト用の読み取り方",
	}
}

// fullRules は、すべての規則に正しい値を入れた WeatherRules を返す。
func fullRules() advisor.WeatherRules {
	return advisor.WeatherRules{
		RainSkipMM:      threshold(10, advisor.UnitMM),
		RainMaybeProbPc: threshold(50, advisor.UnitPercent),
		HumidityHighPc: map[domain.WaterTendency]*advisor.Threshold{
			"":                   threshold(80, advisor.UnitPercent),
			domain.WaterLess:     threshold(70, advisor.UnitPercent),
			domain.WaterModerate: threshold(80, advisor.UnitPercent),
			domain.WaterMore:     threshold(90, advisor.UnitPercent),
		},
		HumidityLowPc: map[domain.WaterTendency]*advisor.Threshold{
			"": threshold(30, advisor.UnitPercent),
		},
		StrongSun:    threshold(6, advisor.UnitUVIndex),
		ColdOutdoorC: threshold(10, advisor.UnitCelsius),
		WindowColdC:  threshold(5, advisor.UnitCelsius),
		HeatC:        threshold(35, advisor.UnitCelsius),
		WindMS:       threshold(15, advisor.UnitMS),
	}
}

func TestWeatherRules_Validate_OK(t *testing.T) {
	tests := []struct {
		name  string
		rules func() advisor.WeatherRules
	}{
		{"値のない規則は検証しない", func() advisor.WeatherRules { return advisor.WeatherRules{} }},
		{"すべての規則に正しい値", fullRules},
		{"日差しは日射量でもよい", func() advisor.WeatherRules {
			r := fullRules()
			r.StrongSun = threshold(20, advisor.UnitMJPerM2)
			return r
		}},
		{"寒さのしきい値は氷点下でもよい", func() advisor.WeatherRules {
			r := fullRules()
			r.ColdOutdoorC = threshold(-1, advisor.UnitCelsius)
			return r
		}},
		{"気温は氷点下でもよい", func() advisor.WeatherRules {
			r := fullRules()
			r.WindowColdC = threshold(-5, advisor.UnitCelsius)
			return r
		}},
		{"湿度は0と100の端でもよい", func() advisor.WeatherRules {
			r := fullRules()
			r.HumidityLowPc[""] = threshold(0, advisor.UnitPercent)
			r.HumidityHighPc[""] = threshold(100, advisor.UnitPercent)
			return r
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.rules().Validate(); err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
		})
	}
}

func TestWeatherRules_Validate_Errors(t *testing.T) {
	tests := []struct {
		name   string
		modify func(r *advisor.WeatherRules)
		want   string // エラーの文に含まれるべき文字列（規則の名前と、問題）
	}{
		{"出典がない", func(r *advisor.WeatherRules) { r.HeatC.Sources = nil }, "heat_c: no source"},
		{"出典の URL が https でない", func(r *advisor.WeatherRules) { r.WindMS.Sources[0].URL = "http://example.com" }, "wind_ms: sources[0].url"},
		{"出典の URL が空", func(r *advisor.WeatherRules) { r.WindMS.Sources[0].URL = "" }, "wind_ms: sources[0].url"},
		{"出典の題名が空", func(r *advisor.WeatherRules) { r.RainSkipMM.Sources[0].Title = " " }, "rain_skip_mm: sources[0].title"},
		{"出典の確かめた日がない", func(r *advisor.WeatherRules) { r.RainMaybeProbPc.Sources[0].CheckedOn = civil.Date{} }, "rain_maybe_prob_pc: sources[0].checked_on"},
		{"2つめの出典の誤り", func(r *advisor.WeatherRules) {
			r.HeatC.Sources = append(r.HeatC.Sources, advisor.Source{Title: "x", URL: "ftp://x", CheckedOn: civil.Date{Year: 2026, Month: 1, Day: 1}})
		}, "heat_c: sources[1].url"},
		{"読み取り方がない", func(r *advisor.WeatherRules) { r.ColdOutdoorC.Note = "" }, "cold_outdoor_c: note"},
		{"雨の量の単位の誤り", func(r *advisor.WeatherRules) { r.RainSkipMM.Unit = advisor.UnitPercent }, "rain_skip_mm: unit"},
		{"降水確率の単位の誤り", func(r *advisor.WeatherRules) { r.RainMaybeProbPc.Unit = advisor.UnitMM }, "rain_maybe_prob_pc: unit"},
		{"日差しの単位の誤り", func(r *advisor.WeatherRules) { r.StrongSun.Unit = "lux" }, "strong_sun: unit"},
		{"寒さの単位の誤り", func(r *advisor.WeatherRules) { r.ColdOutdoorC.Unit = advisor.UnitMS }, "cold_outdoor_c: unit"},
		{"窓際の冷え込みの単位の誤り", func(r *advisor.WeatherRules) { r.WindowColdC.Unit = "°F" }, "window_cold_c: unit"},
		{"暑さの単位の誤り", func(r *advisor.WeatherRules) { r.HeatC.Unit = "" }, "heat_c: unit"},
		{"風の単位の誤り", func(r *advisor.WeatherRules) { r.WindMS.Unit = "km/h" }, "wind_ms: unit"},
		{"湿度の単位の誤り", func(r *advisor.WeatherRules) { r.HumidityHighPc[domain.WaterMore].Unit = advisor.UnitMM }, "humidity_high_pc[more]: unit"},
		{"降水確率が100を超える", func(r *advisor.WeatherRules) { r.RainMaybeProbPc.Value = 101 }, "rain_maybe_prob_pc: value"},
		{"湿度が負", func(r *advisor.WeatherRules) { r.HumidityLowPc[""].Value = -1 }, "humidity_low_pc[]: value"},
		{"湿度が100を超える", func(r *advisor.WeatherRules) { r.HumidityHighPc[domain.WaterLess].Value = 100.5 }, "humidity_high_pc[less]: value"},
		{"雨の量が負", func(r *advisor.WeatherRules) { r.RainSkipMM.Value = -0.1 }, "rain_skip_mm: value"},
		{"風速が負", func(r *advisor.WeatherRules) { r.WindMS.Value = -1 }, "wind_ms: value"},
		{"UV 指数が負", func(r *advisor.WeatherRules) { r.StrongSun.Value = -1 }, "strong_sun: value"},
		{"寒さのしきい値が低すぎる", func(r *advisor.WeatherRules) { r.ColdOutdoorC.Value = -51 }, "cold_outdoor_c: value"},
		{"気温が高すぎる", func(r *advisor.WeatherRules) { r.HeatC.Value = 61 }, "heat_c: value"},
		{"気温が低すぎる", func(r *advisor.WeatherRules) { r.WindowColdC.Value = -51 }, "window_cold_c: value"},
		{"値が NaN", func(r *advisor.WeatherRules) { r.HeatC.Value = math.NaN() }, "heat_c: value"},
		{"値が無限大", func(r *advisor.WeatherRules) { r.RainSkipMM.Value = math.Inf(1) }, "rain_skip_mm: value"},
		{"湿度の傾向が不明", func(r *advisor.WeatherRules) {
			r.HumidityHighPc["often"] = threshold(80, advisor.UnitPercent)
		}, `humidity_high_pc[often]: unknown water tendency`},
		{"湿度の値が nil", func(r *advisor.WeatherRules) { r.HumidityLowPc[domain.WaterLess] = nil }, "humidity_low_pc[less]: nil"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fullRules()
			tt.modify(&r)
			err := r.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want an error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestWeatherRules_Validate_ReportsAllErrors(t *testing.T) {
	r := fullRules()
	r.HeatC.Sources = nil
	r.WindMS.Unit = "km/h"
	err := r.Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want errors")
	}
	for _, want := range []string{"heat_c: no source", "wind_ms: unit"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() = %q, want it to contain %q", err, want)
		}
	}
}

// 本番の値は、docs/decisions/0041・0042 で決めたものだけである。出典のない規則は nil のままにする（要件8-2）。
func TestDefaultWeatherRules(t *testing.T) {
	r := advisor.DefaultWeatherRules
	if err := r.Validate(); err != nil {
		t.Fatalf("DefaultWeatherRules.Validate() = %v", err)
	}

	for name, th := range map[string]*advisor.Threshold{"HeatC": r.HeatC, "WindMS": r.WindMS} {
		if th == nil {
			t.Fatalf("%s is nil, want the value decided in docs/decisions/0041", name)
		}
	}
	if r.HeatC.Value != 35 || r.HeatC.Unit != advisor.UnitCelsius {
		t.Errorf("HeatC = %v %s, want 35 ℃", r.HeatC.Value, r.HeatC.Unit)
	}
	if r.WindMS.Value != 15 || r.WindMS.Unit != advisor.UnitMS {
		t.Errorf("WindMS = %v %s, want 15 m/s", r.WindMS.Value, r.WindMS.Unit)
	}
	// 寒さは docs/decisions/0042 で決めた「最低気温が 50°F（10℃）を下回ったら」。出典は本文で確かめた2つの大学の情報
	if th := r.ColdOutdoorC; th == nil {
		t.Error("ColdOutdoorC is nil, want the value decided in docs/decisions/0042")
	} else if th.Value != 10 || th.Unit != advisor.UnitCelsius || len(th.Sources) != 2 ||
		th.Sources[0].CheckedOn != (civil.Date{Year: 2026, Month: 12, Day: 22}) {
		t.Errorf("ColdOutdoorC = %+v, want 10 ℃ with the two sources checked on 2026-12-22", th)
	}

	unsourced := map[string]bool{
		"RainSkipMM":      r.RainSkipMM != nil,
		"RainMaybeProbPc": r.RainMaybeProbPc != nil,
		"HumidityHighPc":  len(r.HumidityHighPc) > 0,
		"HumidityLowPc":   len(r.HumidityLowPc) > 0,
		"StrongSun":       r.StrongSun != nil,
		"WindowColdC":     r.WindowColdC != nil,
	}
	for name, set := range unsourced {
		if set {
			t.Errorf("%s is set, but docs/decisions/0041 found no source for it. Add a new decision record before setting it", name)
		}
	}
}

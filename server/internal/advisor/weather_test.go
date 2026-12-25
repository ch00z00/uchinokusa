package advisor_test

import (
	"reflect"
	"slices"
	"testing"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

var (
	weatherToday    = civil.Date{Year: 2026, Month: 8, Day: 10}
	weatherPlantID  = uuid.MustParse("0193f000-0000-7000-8000-000000000001")
	weatherOutdoors = &domain.Location{LocationProfile: domain.LocationProfile{Name: "ベランダ", IsIndoor: false}}
	weatherIndoors  = &domain.Location{LocationProfile: domain.LocationProfile{Name: "リビング", IsIndoor: true}}
)

func f64(v float64) *float64 { return &v }

// weatherContext は、今日と明日の予報を持つ、屋外の植物の評価の情報である。
func weatherContext(today, tomorrow domain.WeatherDay) advisor.Context {
	today.Date, tomorrow.Date = weatherToday, weatherToday.AddDays(1)
	return advisor.Context{
		Trigger: advisor.TriggerWeatherUpdated,
		Today:   weatherToday,
		Subject: advisor.Subject{
			Plant:    domain.Plant{ID: weatherPlantID, PlantProfile: domain.PlantProfile{Name: "オリーブ"}},
			Location: weatherOutdoors,
			Forecast: &domain.Forecast{Days: []domain.WeatherDay{today, tomorrow}},
		},
	}
}

// testWeatherRules は、暑さ 35℃・風 15 m/s の仮のしきい値である。
func testWeatherRules() advisor.WeatherRules {
	return advisor.WeatherRules{HeatC: threshold(35, advisor.UnitCelsius), WindMS: threshold(15, advisor.UnitMS)}
}

func TestWeather_IDAndTriggers(t *testing.T) {
	t.Parallel()
	w := advisor.Weather{}
	if w.ID() != "weather.v1" || w.ID() != advisor.WeatherAdvisorID {
		t.Errorf("ID() = %q", w.ID())
	}
	// 日が変わったら保存済みの予報で作り直し（daily）、予報が変わったら作り直す（weather_updated）
	if got := w.Triggers(); !slices.Equal(got, []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerWeatherUpdated, advisor.TriggerPlacementChanged}) {
		t.Errorf("Triggers() = %v", got)
	}
}

func TestWeather_HeatAndWind(t *testing.T) {
	t.Parallel()
	// 屋外の助言は、規則ごとに世帯に1件にまとめる（weather-advice 要件11-1）。植物名は文言に入れず、
	// アプリが対象の植物の一覧で示す。重複防止のキーは、保存のときに「まとめの鍵:日付」で作る
	heat := advisor.Proposal{
		Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		MessageKey: "weather.heat_outdoor",
		ReasonKey:  "weather.heat_outdoor.reason", ReasonParams: map[string]any{"tempMax": 35.5, "threshold": 35.0},
		ValidFrom: weatherToday, ValidUntil: weatherToday,
		GroupKey: "weather:heat_outdoor",
	}
	wind := advisor.Proposal{
		Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		MessageKey: "weather.wind_outdoor",
		ReasonKey:  "weather.wind_outdoor.reason", ReasonParams: map[string]any{"windMax": 15.0, "threshold": 15.0},
		ValidFrom: weatherToday, ValidUntil: weatherToday,
		GroupKey: "weather:wind_outdoor",
	}

	tests := []struct {
		name  string
		in    func() advisor.Context
		rules func() advisor.WeatherRules
		want  []advisor.Proposal
	}{
		{
			name: "屋外で、最高気温がしきい値を超え、風がしきい値ちょうどなら、暑さと風の両方",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{TempMaxC: f64(35.5), WindMaxMS: f64(15)}, domain.WeatherDay{})
			},
			want: []advisor.Proposal{heat, wind},
		},
		{
			name: "最高気温がしきい値ちょうどなら、暑さは出さない（出典の「超える」）",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{TempMaxC: f64(35), WindMaxMS: f64(3)}, domain.WeatherDay{})
			},
		},
		{
			name: "風はしきい値未満なら出さない",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{TempMaxC: f64(20), WindMaxMS: f64(14.9)}, domain.WeatherDay{})
			},
		},
		{
			name: "風は平均風速で比べ、瞬間風速が強くても平均が弱ければ出さない",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{WindMaxMS: f64(8), GustMaxMS: f64(25)}, domain.WeatherDay{})
			},
		},
		{
			name: "今日の予報で決め、明日が暑くても今日は出さない",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{TempMaxC: f64(30), WindMaxMS: f64(2)}, domain.WeatherDay{TempMaxC: f64(38), WindMaxMS: f64(20)})
			},
		},
		{
			name: "室内の植物には出さない",
			in: func() advisor.Context {
				in := weatherContext(domain.WeatherDay{TempMaxC: f64(38), WindMaxMS: f64(20)}, domain.WeatherDay{})
				in.Location = weatherIndoors
				return in
			},
		},
		{
			name: "置き場所が未設定なら出さない（要件4-5）",
			in: func() advisor.Context {
				in := weatherContext(domain.WeatherDay{TempMaxC: f64(38), WindMaxMS: f64(20)}, domain.WeatherDay{})
				in.Location = nil
				return in
			},
		},
		{
			name: "予報がなければ出さない",
			in: func() advisor.Context {
				in := weatherContext(domain.WeatherDay{}, domain.WeatherDay{})
				in.Forecast = nil
				return in
			},
		},
		{
			name: "今日の予報がなければ出さない",
			in: func() advisor.Context {
				in := weatherContext(domain.WeatherDay{TempMaxC: f64(38), WindMaxMS: f64(20)}, domain.WeatherDay{})
				in.Today = weatherToday.AddDays(-1)
				return in
			},
		},
		{
			name: "予報の項目がなければ、その規則は出さない",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{WindMaxMS: f64(20)}, domain.WeatherDay{})
			},
			want: []advisor.Proposal{func() advisor.Proposal {
				p := wind
				p.ReasonParams = map[string]any{"windMax": 20.0, "threshold": 15.0}
				return p
			}()},
		},
		{
			name: "しきい値がない規則は出さない（要件8-2）",
			in: func() advisor.Context {
				return weatherContext(domain.WeatherDay{TempMaxC: f64(38), WindMaxMS: f64(20)}, domain.WeatherDay{})
			},
			rules: func() advisor.WeatherRules { return advisor.WeatherRules{} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rules := testWeatherRules()
			if tt.rules != nil {
				rules = tt.rules()
			}
			got, err := advisor.Weather{Rules: rules}.Advise(t.Context(), tt.in())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Fatalf("Advise() =\n%+v\nwant\n%+v", got, tt.want)
			}
			for _, p := range got {
				if err := p.Validate(); err != nil {
					t.Errorf("proposal %s is invalid: %v", p.GroupKey, err)
				}
			}
		})
	}
}

// coldContext は、on の日の、冬は室内で管理する種類（モンステラ）の屋外の植物の評価の情報である。今日の最低気温は tempMin。
func coldContext(on civil.Date, tempMin, tomorrowMin *float64) advisor.Context {
	winterIndoor := true
	return advisor.Context{
		Trigger: advisor.TriggerDaily,
		Today:   on,
		Subject: advisor.Subject{
			Household: domain.Household{Hemisphere: domain.HemisphereNorth},
			Plant:     domain.Plant{ID: weatherPlantID, PlantProfile: domain.PlantProfile{Name: "モンステラ"}},
			Species:   &domain.Species{Slug: "monstera-deliciosa", WinterIndoor: &winterIndoor},
			Location:  weatherOutdoors,
			Forecast: &domain.Forecast{Days: []domain.WeatherDay{
				{Date: on, TempMinC: tempMin}, {Date: on.AddDays(1), TempMinC: tomorrowMin},
			}},
		},
	}
}

func TestWeather_ColdOutdoor(t *testing.T) {
	t.Parallel()
	november := civil.Date{Year: 2026, Month: 11, Day: 20} // 北半球の秋（冬の期間ではない）
	cold := func(on civil.Date, tempMin float64) advisor.Proposal {
		return advisor.Proposal{
			Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
			MessageKey: "weather.cold_outdoor",
			ReasonKey:  "weather.cold_outdoor.reason", ReasonParams: map[string]any{"tempMin": tempMin, "threshold": 10.0},
			ValidFrom: on, ValidUntil: on,
			GroupKey: "weather:cold_outdoor",
		}
	}
	rules := func() advisor.WeatherRules {
		r := testWeatherRules()
		r.ColdOutdoorC = threshold(10, advisor.UnitCelsius)
		return r
	}

	tests := []struct {
		name  string
		in    func() advisor.Context
		rules func() advisor.WeatherRules
		want  []advisor.Proposal
	}{
		{
			name: "屋外の、冬は室内で管理する種類で、今日の最低気温がしきい値を下回れば、室内に取り込む",
			in:   func() advisor.Context { return coldContext(november, f64(9.9), nil) },
			want: []advisor.Proposal{cold(november, 9.9)},
		},
		{
			name: "最低気温がしきい値ちょうどなら出さない（出典の「下回ったら」）",
			in:   func() advisor.Context { return coldContext(november, f64(10), nil) },
		},
		{
			name: "今日の予報で決め、明日が寒くても今日は出さない",
			in:   func() advisor.Context { return coldContext(november, f64(12), f64(3)) },
		},
		{
			name: "最低気温の予報がなければ出さない",
			in:   func() advisor.Context { return coldContext(november, nil, f64(3)) },
		},
		{
			name: "暑さ・風と同じ日なら、設計の表の順（寒さ・暑さ・風）に並べる",
			in: func() advisor.Context {
				in := coldContext(november, f64(5), nil)
				in.Forecast.Days[0].WindMaxMS = f64(15)
				return in
			},
			want: []advisor.Proposal{cold(november, 5), {
				Kind: domain.SuggestionDo, Action: domain.SuggestionInfo, MessageKey: "weather.wind_outdoor",
				ReasonKey: "weather.wind_outdoor.reason", ReasonParams: map[string]any{"windMax": 15.0, "threshold": 15.0},
				ValidFrom: november, ValidUntil: november, GroupKey: "weather:wind_outdoor",
			}},
		},
		{
			name: "種類の「冬は室内で管理する」が未設定（寒さに強い種類など）なら出さない（要件6-5）",
			in: func() advisor.Context {
				in := coldContext(november, f64(3), nil)
				in.Species = &domain.Species{Slug: "schefflera"}
				return in
			},
		},
		{
			name: "「冬は室内で管理する」が false でも出さない（false は植物マスタの検証と DB で入らないが、true のときだけ出す）",
			in: func() advisor.Context {
				in := coldContext(november, f64(3), nil)
				no := false
				in.Species = &domain.Species{Slug: "x", WinterIndoor: &no}
				return in
			},
		},
		{
			name: "植物マスタと紐づかない植物には出さない（要件6-5）",
			in: func() advisor.Context {
				in := coldContext(november, f64(3), nil)
				in.Species = nil
				return in
			},
		},
		{
			name: "室内の植物には出さない",
			in: func() advisor.Context {
				in := coldContext(november, f64(3), nil)
				in.Location = weatherIndoors
				return in
			},
		},
		{
			name: "北半球の冬の期間（12月）は、冬の警告に任せて出さない（要件6-6）",
			in:   func() advisor.Context { return coldContext(civil.Date{Year: 2026, Month: 12, Day: 1}, f64(3), nil) },
		},
		{
			name: "北半球の冬の期間の終わり（2月末日）も出さない",
			in:   func() advisor.Context { return coldContext(civil.Date{Year: 2027, Month: 2, Day: 28}, f64(3), nil) },
		},
		{
			name: "北半球の冬が明けた3月1日は出す",
			in:   func() advisor.Context { return coldContext(civil.Date{Year: 2027, Month: 3, Day: 1}, f64(3), nil) },
			want: []advisor.Proposal{cold(civil.Date{Year: 2027, Month: 3, Day: 1}, 3)},
		},
		{
			name: "南半球では、12月は冬の期間ではないので出す",
			in: func() advisor.Context {
				in := coldContext(civil.Date{Year: 2026, Month: 12, Day: 1}, f64(3), nil)
				in.Household.Hemisphere = domain.HemisphereSouth
				return in
			},
			want: []advisor.Proposal{cold(civil.Date{Year: 2026, Month: 12, Day: 1}, 3)},
		},
		{
			name: "南半球の冬の期間（7月）は出さない",
			in: func() advisor.Context {
				in := coldContext(civil.Date{Year: 2026, Month: 7, Day: 1}, f64(3), nil)
				in.Household.Hemisphere = domain.HemisphereSouth
				return in
			},
		},
		{
			name:  "しきい値がなければ出さない（要件8-2）",
			in:    func() advisor.Context { return coldContext(november, f64(3), nil) },
			rules: testWeatherRules,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := rules()
			if tt.rules != nil {
				r = tt.rules()
			}
			got, err := advisor.Weather{Rules: r}.Advise(t.Context(), tt.in())
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Fatalf("Advise() =\n%+v\nwant\n%+v", got, tt.want)
			}
			for _, p := range got {
				if err := p.Validate(); err != nil {
					t.Errorf("proposal %s is invalid: %v", p.GroupKey, err)
				}
			}
		})
	}
}

// 本番の値（docs/decisions/0041・0042）でも、寒さ・暑さ・風を出す。
func TestWeather_DefaultRules(t *testing.T) {
	t.Parallel()
	got, err := advisor.Weather{Rules: advisor.DefaultWeatherRules}.Advise(t.Context(),
		weatherContext(domain.WeatherDay{TempMaxC: f64(36), WindMaxMS: f64(16)}, domain.WeatherDay{}))
	if err != nil || len(got) != 2 {
		t.Fatalf("Advise() = %+v, %v", got, err)
	}
	got, err = advisor.Weather{Rules: advisor.DefaultWeatherRules}.Advise(t.Context(),
		coldContext(civil.Date{Year: 2026, Month: 11, Day: 20}, f64(9.5), nil))
	if err != nil || len(got) != 1 || got[0].GroupKey != "weather:cold_outdoor" {
		t.Fatalf("Advise() = %+v, %v, want the cold advice", got, err)
	}
}

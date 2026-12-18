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
	if got := w.Triggers(); !slices.Equal(got, []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerWeatherUpdated}) {
		t.Errorf("Triggers() = %v", got)
	}
}

func TestWeather_HeatAndWind(t *testing.T) {
	t.Parallel()
	heat := advisor.Proposal{
		Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		MessageKey: "weather.heat_outdoor", MessageParams: map[string]any{"plantName": "オリーブ"},
		ReasonKey: "weather.heat_outdoor.reason", ReasonParams: map[string]any{"tempMax": 35.5, "threshold": 35.0},
		ValidFrom: weatherToday, ValidUntil: weatherToday,
		DedupeKey: "weather:heat_outdoor:" + weatherPlantID.String() + ":-:2026-08-10",
	}
	wind := advisor.Proposal{
		Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
		MessageKey: "weather.wind_outdoor", MessageParams: map[string]any{"plantName": "オリーブ"},
		ReasonKey: "weather.wind_outdoor.reason", ReasonParams: map[string]any{"windMax": 15.0, "threshold": 15.0},
		ValidFrom: weatherToday, ValidUntil: weatherToday,
		DedupeKey: "weather:wind_outdoor:" + weatherPlantID.String() + ":-:2026-08-10",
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
					t.Errorf("proposal %s is invalid: %v", p.DedupeKey, err)
				}
			}
		})
	}
}

// 本番の値（docs/decisions/0041）でも、暑さと風を出す。
func TestWeather_DefaultRules(t *testing.T) {
	t.Parallel()
	got, err := advisor.Weather{Rules: advisor.DefaultWeatherRules}.Advise(t.Context(),
		weatherContext(domain.WeatherDay{TempMaxC: f64(36), WindMaxMS: f64(16)}, domain.WeatherDay{}))
	if err != nil || len(got) != 2 {
		t.Fatalf("Advise() = %+v, %v", got, err)
	}
}

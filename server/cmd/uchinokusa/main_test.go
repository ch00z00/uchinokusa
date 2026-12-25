package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/pgtest"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/config"
)

func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

var validEnv = map[string]string{"DATABASE_URL": "postgres://localhost:5432/uchinokusa"}

func TestRun_Usage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "サブコマンドがない", args: nil},
		{name: "知らないサブコマンド", args: []string{"unknown"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := run(context.Background(), tt.args, envFrom(validEnv), io.Discard)
			if !errors.Is(err, errUsage) {
				t.Errorf("run() error = %v, want errUsage", err)
			}
		})
	}
}

func TestRun_InvalidConfig(t *testing.T) {
	t.Parallel()

	err := run(context.Background(), []string{"serve"}, envFrom(map[string]string{}), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("run() error = %v, want config error about DATABASE_URL", err)
	}
}

// 天気の助言の園芸の値に誤りがあれば、DB につなぐ前に起動をやめる（要件8-2）。
// DefaultWeatherRules（パッケージの変数）を書き換えるので、並列にしない。
func TestRun_ServeRejectsInvalidWeatherRules(t *testing.T) {
	saved := advisor.DefaultWeatherRules
	t.Cleanup(func() { advisor.DefaultWeatherRules = saved })
	advisor.DefaultWeatherRules = advisor.WeatherRules{
		HeatC: &advisor.Threshold{Value: 35, Unit: advisor.UnitCelsius, Note: "出典がない"},
	}

	env := envFrom(map[string]string{
		"DATABASE_URL":    "postgres://127.0.0.1:1/unreachable",
		"INVITE_BASE_URL": "https://example.com/invite",
	})
	err := run(context.Background(), []string{"serve"}, env, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "weather rules") || !strings.Contains(err.Error(), "heat_c: no source") {
		t.Errorf("run(serve) error = %v, want a weather rules error about heat_c", err)
	}
}

// seed は、何度実行しても同じ結果になる（植物マスタの行が重ならない）。
func TestRun_Seed(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dbURL := pgtest.NewEmptyURL(t)
	env := envFrom(map[string]string{"DATABASE_URL": dbURL})

	if err := run(ctx, []string{"migrate"}, env, io.Discard); err != nil {
		t.Fatalf("run(migrate) error = %v", err)
	}
	for i := range 2 {
		if err := run(ctx, []string{"seed"}, env, io.Discard); err != nil {
			t.Fatalf("run(seed) #%d error = %v", i+1, err)
		}
	}

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var total, distinct int
	if err := conn.QueryRow(ctx, `SELECT count(*), count(DISTINCT slug) FROM species`).Scan(&total, &distinct); err != nil {
		t.Fatal(err)
	}
	if total < 30 || total != distinct {
		t.Errorf("species: total = %d, distinct slugs = %d, want at least 30 and no duplicates", total, distinct)
	}
}

func TestRun_Migrate(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dbURL := pgtest.NewEmptyURL(t)

	if err := run(ctx, []string{"migrate"}, envFrom(map[string]string{"DATABASE_URL": dbURL}), io.Discard); err != nil {
		t.Fatalf("run(migrate) error = %v", err)
	}

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var exists bool
	if err := conn.QueryRow(ctx, `SELECT to_regclass('public.care_records') IS NOT NULL`).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Error("care_records table does not exist after migrate")
	}
}

// 天気の提供元は、設定（WEATHER_PROVIDER）で選ぶ。
func TestNewWeatherProvider(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		provider config.WeatherProvider
		wantName string
	}{
		{config.WeatherOpenMeteo, "open-meteo"},
		{config.WeatherFake, "fake"},
	} {
		p := newWeatherProvider(config.Config{WeatherProvider: tt.provider}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if p.Name() != tt.wantName {
			t.Errorf("newWeatherProvider(%q).Name() = %q, want %q", tt.provider, p.Name(), tt.wantName)
		}
	}
}

// 天気の助言のプロバイダが、日次と予報の更新のきっかけで、本番の規則で呼ばれる（weather-advice タスク 4.5）。
// 植え替えのプロバイダは、日次と予報の更新では呼ばれない（植え替えのきっかけは植物の登録とタスクの予定日の変更）。
// 冬の取り込みの警告のプロバイダは、日次で呼ばれ、予報の更新では呼ばれない（天気によらないため。weather-advice タスク 8.4）。
func TestNewAdvisors(t *testing.T) {
	t.Parallel()
	reg, err := newAdvisors()
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.For(advisor.TriggerDaily); len(got) != 2 || got[1].ID() != advisor.WinterAdvisorID {
		t.Fatalf("For(daily) = %v, want the weather and winter advisors", got)
	}
	if got := reg.For(advisor.TriggerWeatherUpdated); len(got) != 1 {
		t.Fatalf("For(weather_updated) = %v, want only the weather advisor", got)
	}
	for _, trigger := range []advisor.Trigger{advisor.TriggerDaily, advisor.TriggerWeatherUpdated} {
		got := reg.For(trigger)
		w, ok := got[0].(advisor.Weather)
		if !ok {
			t.Fatalf("For(%s)[0] = %T, want advisor.Weather", trigger, got[0])
		}
		if w.Rules.HeatC != advisor.DefaultWeatherRules.HeatC || w.Rules.WindMS != advisor.DefaultWeatherRules.WindMS {
			t.Errorf("For(%s): rules = %+v, want DefaultWeatherRules", trigger, w.Rules)
		}
	}
	if got := reg.For(advisor.TriggerPlantCreated); len(got) != 1 || got[0].ID() != (advisor.Repotting{}).ID() {
		t.Errorf("For(plant_created) = %v, want only the repotting advisor", got)
	}
}

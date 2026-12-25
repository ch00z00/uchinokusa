//go:build perf

package perf_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// apiTarget は、今日やること一覧とカレンダーの API の、p95 の目標である（設計の「性能」。要件20-4 の2秒に余裕を持たせた値）。
const apiTarget = 300 * time.Millisecond

const (
	plantCount = 200
	// 1株に、水やり（毎週）・肥料（毎月）・植え替え（1年ごと）の3つで、600件
	tasksPerPlant = 3
	// 家族で2年使った量の記録とメモ（水やり 104回・肥料 24回を200株で、約2万6千件。メモは1株10件）
	wateringRecords    = 104
	fertilizingRecords = 24
	notesPerPlant      = 10
	locationCount      = 10

	warmups  = 10
	requests = 100

	// 天気の助言（weather-advice タスク 5.2）。植物の半分を屋外に置き、屋外の株に2年間、毎日1件の天気の助言が出た量にする
	adviceDays = 730
	// 天気の予報の表には、ほかの世帯の地点の予報もある（地点ごとに、昨日から7日分）
	otherWeatherPoints = 500
	forecastDays       = 7
)

// addWeather は、世帯に地点と予報、天気の助言を加える（weather-advice タスク 5.2）。
//   - 世帯の地点（と、ほかの地点）の、昨日から forecastDays 日分の予報
//   - 偶数番の置き場所を屋外にし、過去 adviceDays 日の、屋外の植物をまとめた暑さの助言（撤回済み）と、今日の未回答の助言
//   - 今日以前の水やりのタスクの半分に、今日の「やらない方がよい」助言
func addWeather(t *testing.T, s *server, household uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	s.exec(t, `UPDATE households SET region_prefecture = '東京都', region_city = '世田谷区', weather_status = 'active', weather_lat = 35.7, weather_lon = 139.7
		WHERE id = $1`, household)
	s.exec(t, `
		INSERT INTO weather_forecasts (grid_lat, grid_lon, forecast_date, provider, fetched_at, weather_code, temp_max_c, temp_min_c,
		  precipitation_mm, precip_probability, humidity_mean, humidity_min, uv_index_max, shortwave_sum_mj, sunshine_hours, wind_max_ms, gust_max_ms)
		SELECT pt.lat, pt.lon, CURRENT_DATE + d, 'open-meteo', now() - interval '1 hour', 1, 36.0, 24.0, 0, 10, 60, 45, 8, 25, 10, 3, 6
		FROM (SELECT 35.7 AS lat, 139.7 AS lon UNION ALL
		      SELECT 30.0 + (i / 100) * 0.1, 130.0 + (i % 100) * 0.1 FROM generate_series(1, $1::int) i) pt
		CROSS JOIN generate_series(-1, $2::int - 2) d`,
		otherWeatherPoints, forecastDays)
	s.exec(t, `UPDATE locations SET is_indoor = false
		WHERE id IN (SELECT id FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM locations WHERE household_id = $1) l WHERE n % 2 = 0)`, household)
	// 暑さの助言は世帯で1日1件にまとめ、屋外の植物を対象に結びつける（タスク 8.2）。
	// 過去の分（d > 0）は撤回済み、今日の分（d = 0）は未回答
	s.exec(t, `
		INSERT INTO suggestions (household_id, provider_id, kind, action, message_key, reason_key, reason_params,
		  valid_from, valid_until, status, dedupe_key, group_key, created_at)
		SELECT $1, 'weather.v1', 'do', 'info', 'weather.heat_outdoor', 'weather.heat_outdoor.reason', '{"tempMax": 36, "threshold": 35}',
		  CURRENT_DATE - d, CURRENT_DATE - d, CASE WHEN d = 0 THEN 'pending' ELSE 'expired' END,
		  'weather:heat_outdoor:' || (CURRENT_DATE - d), 'weather:heat_outdoor', now() - make_interval(days => d)
		FROM generate_series(0, $2::int - 1) d`,
		household, adviceDays)
	s.exec(t, `
		INSERT INTO suggestion_targets (suggestion_id, plant_id, household_id)
		SELECT sg.id, p.id, p.household_id
		FROM suggestions sg
		JOIN plants p ON p.household_id = sg.household_id
		JOIN locations l ON l.id = p.location_id AND NOT l.is_indoor
		WHERE sg.household_id = $1 AND sg.group_key IS NOT NULL`,
		household)
	// 昨日までで切れた隠し（今日の結果には影響しないが、隠しの検索は毎回走る）も置いておく
	s.exec(t, `
		INSERT INTO advice_hides (user_id, household_id, plant_id, group_key, hidden_until)
		SELECT m.user_id, p.household_id, p.id, 'weather:heat_outdoor', CURRENT_DATE - 1
		FROM plants p JOIN locations l ON l.id = p.location_id AND NOT l.is_indoor
		JOIN memberships m ON m.household_id = p.household_id
		WHERE p.household_id = $1`,
		household)
	s.exec(t, `
		INSERT INTO suggestions (household_id, plant_id, task_id, provider_id, kind, action, condition_text, message_key, reason_key,
		  valid_from, valid_until, dedupe_key)
		SELECT t.household_id, t.plant_id, t.id, 'weather.v1', 'avoid', 'skip_today', NULL, 'weather.rain_skip', 'weather.rain_skip.reason',
		  CURRENT_DATE, CURRENT_DATE, 'weather:rain_skip:' || t.plant_id || ':' || t.id || ':' || CURRENT_DATE
		FROM (SELECT *, row_number() OVER (ORDER BY id) AS n FROM care_tasks
		      WHERE household_id = $1 AND kind = 'watering' AND next_due_on <= CURRENT_DATE) t
		WHERE t.n % 2 = 0`,
		household)
	s.exec(t, `ANALYZE`)

	var forecasts, suggestions, pending int
	if err := s.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM weather_forecasts),
		(SELECT count(*) FROM suggestions WHERE household_id = $1),
		(SELECT count(*) FROM suggestions WHERE household_id = $1 AND status = 'pending')`, household).Scan(&forecasts, &suggestions, &pending); err != nil {
		t.Fatal(err)
	}
	t.Logf("天気：予報 %d 行・提案 %d 件（未回答 %d 件）", forecasts, suggestions, pending)
}

// bigHousehold は、植物200株・タスク600件の世帯を作り、オーナーの UID・世帯・植物の ID を返す。
// API を1件ずつ呼ぶと時間がかかるので、SQL でまとめて入れる。値は API の検証を通る範囲にする。
func bigHousehold(t *testing.T, s *server) (owner string, household uuid.UUID, plants []uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	owner = "perf-owner"

	var ownerID uuid.UUID
	if err := s.pool.QueryRow(ctx, `INSERT INTO users (firebase_uid, display_name, auth_provider) VALUES ($1, 'オーナー', 'google.com') RETURNING id`, owner).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	if err := s.pool.QueryRow(ctx, `INSERT INTO households (name) VALUES ('自宅') RETURNING id`).Scan(&household); err != nil {
		t.Fatal(err)
	}
	s.exec(t, `INSERT INTO memberships (household_id, user_id, role) VALUES ($1, $2, 'owner')`, household, ownerID)
	s.exec(t, `INSERT INTO locations (household_id, name) SELECT $1, '置き場所' || i FROM generate_series(1, $2::int) i`, household, locationCount)
	s.exec(t, `
		INSERT INTO plants (household_id, name, location_id)
		SELECT $1, '植物' || lpad(i::text, 3, '0'), l.id
		FROM generate_series(1, $2::int) i
		JOIN (SELECT id, row_number() OVER (ORDER BY id) - 1 AS n FROM locations WHERE household_id = $1) l ON l.n = i % $3::int`,
		household, plantCount, locationCount)

	// 予定日は、今日の10日前から10日後に散らす（半分ほどが、今日やること一覧に入る）
	s.exec(t, `
		INSERT INTO care_tasks (household_id, plant_id, kind, interval_value, interval_unit, next_due_on, condition_text)
		SELECT $1, p.id, k.kind, k.value, k.unit, CURRENT_DATE + ((p.n * 7 + k.offset_days) % 21 - 10)::int, '土の表面が乾いていたら'
		FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM plants WHERE household_id = $1) p
		CROSS JOIN (VALUES ('watering', 1, 'week', 0), ('fertilizing', 1, 'month', 3), ('repotting', 12, 'month', 5)) k(kind, value, unit, offset_days)`,
		household)
	s.exec(t, `
		INSERT INTO care_records (household_id, plant_id, task_id, task_kind, outcome, performed_on, actor_user_id, actor_display_name, cycle_seq)
		SELECT t.household_id, t.plant_id, t.id, t.kind, 'completed',
		  CURRENT_DATE - (g * CASE t.kind WHEN 'watering' THEN 7 ELSE 30 END), $2, 'オーナー', g
		FROM care_tasks t CROSS JOIN generate_series(1, $3::int) g
		WHERE t.household_id = $1 AND (t.kind = 'watering' OR (t.kind = 'fertilizing' AND g <= $4::int))`,
		household, ownerID, wateringRecords, fertilizingRecords)
	s.exec(t, `
		INSERT INTO notes (household_id, plant_id, author_user_id, author_display_name, body, created_at)
		SELECT $1, p.id, $2, 'オーナー', '新しい葉が出てきた', now() - make_interval(days => g * 30)
		FROM plants p CROSS JOIN generate_series(1, $3::int) g WHERE p.household_id = $1`,
		household, ownerID, notesPerPlant)
	// 本番では autovacuum が統計を取るので、同じ状態にしてから測る
	s.exec(t, `ANALYZE`)

	rows, err := s.pool.Query(ctx, `SELECT id FROM plants WHERE household_id = $1 ORDER BY id`, household)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		plants = append(plants, id)
	}

	var tasks, records, due int
	if err := s.pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM care_tasks WHERE household_id = $1),
		(SELECT count(*) FROM care_records WHERE household_id = $1),
		(SELECT count(*) FROM care_tasks WHERE household_id = $1 AND next_due_on <= CURRENT_DATE)`, household).Scan(&tasks, &records, &due); err != nil {
		t.Fatal(err)
	}
	if len(plants) != plantCount || tasks != plantCount*tasksPerPlant {
		t.Fatalf("plants = %d, tasks = %d", len(plants), tasks)
	}
	t.Logf("世帯：植物 %d 株・タスク %d 件（今日以前の予定 %d 件）・記録 %d 件・メモ %d 件", len(plants), tasks, due, records, len(plants)*notesPerPlant)
	return owner, household, plants
}

// measure は、path を返す関数で GET を繰り返し、warmups 回のあとの requests 回の時間を返す。
func measure(t *testing.T, s *server, uid string, path func(i int) string) []time.Duration {
	t.Helper()
	client := &http.Client{Timeout: 10 * time.Second}
	for i := range warmups {
		s.get(t, client, uid, path(i))
	}
	d := make([]time.Duration, 0, requests)
	for i := range requests {
		start := time.Now()
		s.get(t, client, uid, path(i))
		d = append(d, time.Since(start))
	}
	return d
}

// 植物200株・タスク600件の世帯で、今日やること一覧とカレンダーが p95 で 300ms 以内に返る（要件20-4、設計の「性能」）。
// 今日やること一覧は、今日の天気と天気の助言を含めて測る（weather-advice 要件9-2）。
func TestAPI_ResponseTime(t *testing.T) {
	s := newServer(t)
	owner, household, plants := bigHousehold(t, s)
	addWeather(t, s, household)
	month := time.Now().Format("2006-01")
	// 今月は途中までしか記録がないので、記録とメモがそろった先月も測る
	lastMonth := time.Now().AddDate(0, 0, -time.Now().Day()).Format("2006-01")

	// 速いのが「中身が空だから」でないことを、測る前に確かめる
	var today struct {
		Items           []json.RawMessage `json:"items"`
		Weather         *json.RawMessage  `json:"weather"`
		HouseholdAdvice []struct {
			Plants []json.RawMessage `json:"plants"`
		} `json:"householdAdvice"`
	}
	s.getJSON(t, owner, fmt.Sprintf("/v1/households/%s/today", household), &today)
	var calendar struct {
		Records []json.RawMessage `json:"records"`
		Plans   []json.RawMessage `json:"plans"`
		Notes   []json.RawMessage `json:"notes"`
	}
	s.getJSON(t, owner, fmt.Sprintf("/v1/plants/%s/calendar?month=%s", plants[0], lastMonth), &calendar)
	t.Logf("応答の件数：今日やること %d 件、カレンダー（1株・先月）記録 %d 件・予定 %d 件・メモ %d 件", len(today.Items), len(calendar.Records), len(calendar.Plans), len(calendar.Notes))
	if len(today.Items) < plantCount {
		t.Fatalf("today items = %d, want the big list", len(today.Items))
	}
	// 天気と、屋外の植物（半分）をまとめた今日の暑さの助言も返している（weather-advice タスク 5.2・8.2）
	if today.Weather == nil || len(today.HouseholdAdvice) != 1 || len(today.HouseholdAdvice[0].Plants) != plantCount/2 {
		t.Fatalf("weather = %v, householdAdvice = %+v, want the weather and 1 advice for %d plants", today.Weather != nil, len(today.HouseholdAdvice), plantCount/2)
	}
	t.Logf("今日の天気：%v、世帯の助言 %d 件（対象 %d 株）", today.Weather != nil, len(today.HouseholdAdvice), len(today.HouseholdAdvice[0].Plants))

	for _, tt := range []struct {
		name string
		path func(i int) string
	}{
		{"今日やること一覧", func(int) string { return fmt.Sprintf("/v1/households/%s/today", household) }},
		// カレンダーは植物ごとなので、植物を順に替えて呼ぶ（同じ植物の結果だけが DB のキャッシュに載るのを避ける）
		{"カレンダー（今月）", func(i int) string {
			return fmt.Sprintf("/v1/plants/%s/calendar?month=%s", plants[i%len(plants)], month)
		}},
		{"カレンダー（先月）", func(i int) string {
			return fmt.Sprintf("/v1/plants/%s/calendar?month=%s", plants[i%len(plants)], lastMonth)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p50, p95, maxD := stats(measure(t, s, owner, tt.path))
			t.Logf("%d 回：p50 %v・p95 %v・最大 %v（目標 p95 %v 以内）", requests, p50, p95, maxD, apiTarget)
			if p95 > apiTarget {
				t.Errorf("p95 = %v, want <= %v", p95, apiTarget)
			}
		})
	}
}

// placementTarget は、植物の置き場所の変更の p95 の目標である。置き場所を変えると、応答の前に世帯の植物をすべて評価して、
// 天気の助言と冬の警告を作り直す（weather-advice タスク 8.6、要件11-5）。
const placementTarget = 1000 * time.Millisecond

// 植物200株の世帯で、植物の置き場所を室内と屋外のあいだで変える時間を測る（weather-advice タスク 8.6）。
// 変えるたびに、世帯の200株の評価と、まとめた暑さの助言の対象の入れ替えが起きる。
func TestAPI_PlacementChangeTime(t *testing.T) {
	s := newServer(t)
	owner, household, plants := bigHousehold(t, s)
	addWeather(t, s, household)
	var indoor, outdoor uuid.UUID
	if err := s.pool.QueryRow(t.Context(), `SELECT
		(SELECT id FROM locations WHERE household_id = $1 AND is_indoor ORDER BY id LIMIT 1),
		(SELECT id FROM locations WHERE household_id = $1 AND NOT is_indoor ORDER BY id LIMIT 1)`, household).Scan(&indoor, &outdoor); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	// patch は、i 番目の植物を、i が偶数なら屋外に、奇数なら室内に移す
	patch := func(i int) time.Duration {
		t.Helper()
		loc := indoor
		if i%2 == 0 {
			loc = outdoor
		}
		body := strings.NewReader(fmt.Sprintf(`{"locationId":%q}`, loc))
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPatch, fmt.Sprintf("%s/v1/plants/%s", s.url, plants[i%len(plants)]), body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+owner)
		req.Header.Set("Content-Type", "application/json")
		start := time.Now()
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		d := time.Since(start)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("PATCH: status = %d", res.StatusCode)
		}
		return d
	}
	for i := range warmups {
		patch(i)
	}
	const n = 30 // 1回が重いので、ほかの測定より少なくする
	d := make([]time.Duration, 0, n)
	for i := range n {
		d = append(d, patch(warmups+i))
	}
	p50, p95, maxD := stats(d)
	t.Logf("%d 回：p50 %v・p95 %v・最大 %v（目標 p95 %v 以内）", n, p50, p95, maxD, placementTarget)
	if p95 > placementTarget {
		t.Errorf("p95 = %v, want <= %v", p95, placementTarget)
	}
}

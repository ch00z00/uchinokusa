//go:build perf

package perf_test

import (
	"encoding/json"
	"fmt"
	"net/http"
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
)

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
func TestAPI_ResponseTime(t *testing.T) {
	s := newServer(t)
	owner, household, plants := bigHousehold(t, s)
	month := time.Now().Format("2006-01")
	// 今月は途中までしか記録がないので、記録とメモがそろった先月も測る
	lastMonth := time.Now().AddDate(0, 0, -time.Now().Day()).Format("2006-01")

	// 速いのが「中身が空だから」でないことを、測る前に確かめる
	var today struct {
		Items []json.RawMessage `json:"items"`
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

//go:build perf

package perf_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/ws"
)

const (
	// connTarget は、1つの API インスタンスで維持できるべき、WebSocket の同時接続の数である（設計の「性能」）。
	connTarget = 500
	// 100世帯 × 5人の家族が、1台ずつつないでいる想定
	wsHouseholds = 100
	wsMembers    = connTarget / wsHouseholds

	// 接続を保つ時間と、その間の ping の間隔（本番は30秒ごと。ここでは縮めて、保つ間に何度も往復させる）
	holdFor      = 3 * time.Second
	pingInterval = 500 * time.Millisecond
	pingTimeout  = 2 * time.Second
	// deliveryTarget は、書き込みから、世帯の全員の接続に変更が届くまでの上限である。
	// 要件11-1 の「数秒以内に反映」から、アプリが REST で取り直す時間を残した値
	deliveryTarget = time.Second
	dialParallel   = 50
)

// member は、世帯のメンバーの1台の端末の接続である。
type member struct {
	uid       string
	household uuid.UUID
	conn      *websocket.Conn
	changed   chan time.Time // 植物の変更の通知を受け取った時刻
	closed    chan error
}

// manyHouseholds は、100世帯 × 5人のユーザーとメンバーシップを作る。各世帯の最初のメンバーがオーナー。
func manyHouseholds(t *testing.T, s *server) []*member {
	t.Helper()
	s.exec(t, `
		WITH h AS (
		  INSERT INTO households (name) SELECT '世帯' || i FROM generate_series(1, $1::int) i RETURNING id
		), hn AS (
		  SELECT id, row_number() OVER (ORDER BY id) AS n FROM h
		), u AS (
		  INSERT INTO users (firebase_uid, display_name, auth_provider)
		  SELECT 'perf-' || hn.n || '-' || m, 'メンバー' || m, 'google.com'
		  FROM hn CROSS JOIN generate_series(1, $2::int) m
		  RETURNING id, firebase_uid
		)
		INSERT INTO memberships (household_id, user_id, role)
		SELECT hn.id, u.id, CASE WHEN u.firebase_uid LIKE '%-1' THEN 'owner' ELSE 'editor' END
		FROM u JOIN hn ON u.firebase_uid LIKE 'perf-' || hn.n || '-%'`,
		wsHouseholds, wsMembers)

	rows, err := s.pool.Query(t.Context(), `
		SELECT u.firebase_uid, m.household_id FROM memberships m JOIN users u ON u.id = m.user_id
		ORDER BY m.household_id, m.role DESC, u.firebase_uid`) // オーナー（owner）を世帯の先頭に
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var members []*member
	for rows.Next() {
		m := &member{changed: make(chan time.Time, 8), closed: make(chan error, 1)}
		if err := rows.Scan(&m.uid, &m.household); err != nil {
			t.Fatal(err)
		}
		members = append(members, m)
	}
	if len(members) != connTarget {
		t.Fatalf("members = %d, want %d", len(members), connTarget)
	}
	return members
}

// connect は、アプリと同じ手順でつなぐ：Authorization ヘッダーで認証して /v1/ws につなぎ、世帯を購読して、購読の確認を待つ。
// そのあとは受け取りを続ける（受け取りを続けている間だけ、ping に応答できる）。
func (m *member) connect(ctx context.Context, url string) error {
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + m.uid}}})
	if err != nil {
		return fmt.Errorf("dial: %w", err)
	}
	m.conn = conn
	sub, _ := json.Marshal(map[string]any{"type": "subscribe", "householdIds": []uuid.UUID{m.household}})
	if err := conn.Write(ctx, websocket.MessageText, sub); err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	var ack struct {
		Type         string      `json:"type"`
		HouseholdIDs []uuid.UUID `json:"householdIds"`
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		return fmt.Errorf("read subscribed: %w", err)
	}
	if err := json.Unmarshal(data, &ack); err != nil || ack.Type != "subscribed" || len(ack.HouseholdIDs) != 1 || ack.HouseholdIDs[0] != m.household {
		return fmt.Errorf("subscribed = %s", data)
	}
	go m.receive()
	return nil
}

func (m *member) receive() {
	for {
		_, data, err := m.conn.Read(context.Background())
		if err != nil {
			m.closed <- err
			return
		}
		var msg struct {
			Type, Entity string
			HouseholdID  uuid.UUID `json:"householdId"`
		}
		if json.Unmarshal(data, &msg) == nil && msg.Type == "changed" && msg.Entity == "plant" && msg.HouseholdID == m.household {
			m.changed <- time.Now()
		}
	}
}

// 1つのサーバーで、WebSocket の同時接続500本を維持し、変更を全員に配れる（要件11-1、設計の「性能」）。
func TestWebSocket_ConcurrentConnections(t *testing.T) {
	s := newServer(t, func(h *ws.Hub) { h.PingInterval, h.PingTimeout = pingInterval, pingTimeout })
	members := manyHouseholds(t, s)
	url := "ws" + strings.TrimPrefix(s.url, "http") + "/v1/ws"

	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	goroutinesBefore := runtime.NumGoroutine()

	// 1. 500本をつなぐ（同時に dialParallel 本まで）
	start := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, len(members))
	sem := make(chan struct{}, dialParallel)
	for _, m := range members {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			if err := m.connect(ctx, url); err != nil {
				errs <- fmt.Errorf("%s: %w", m.uid, err)
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, m := range members {
			_ = m.conn.CloseNow()
		}
	})
	t.Logf("%d 本をつないで購読した：%v", len(members), time.Since(start))

	var after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&after)
	// クライアント側の接続も同じプロセスにあるので、サーバー側だけの値はこれより小さい
	t.Logf("接続ごと（クライアント側を含む）：ヒープ %.1f KB・goroutine %.1f 個",
		float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/1024/float64(len(members)),
		float64(runtime.NumGoroutine()-goroutinesBefore)/float64(len(members)))

	// 2. ping を往復させながら保つ。1本も切れないこと
	time.Sleep(holdFor)
	for _, m := range members {
		select {
		case err := <-m.closed:
			t.Fatalf("%s: closed while holding: %v", m.uid, err)
		default:
		}
	}
	t.Logf("%v（ping %v ごと）保ち、1本も切れなかった", holdFor, pingInterval)

	// 3. 各世帯のオーナーが植物を1つ登録すると、DB の通知 → LISTEN → Hub で、世帯の全員（500本すべて）に届く
	client := &http.Client{Timeout: 10 * time.Second}
	sentAt := map[uuid.UUID]time.Time{}
	for i := 0; i < len(members); i += wsMembers {
		owner := members[i]
		sentAt[owner.household] = time.Now()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			fmt.Sprintf("%s/v1/households/%s/plants", s.url, owner.household), strings.NewReader(`{"name":"モンステラ"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+owner.uid)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create plant: status = %d", res.StatusCode)
		}
	}
	latencies := make([]time.Duration, 0, len(members))
	deadline := time.After(10 * time.Second)
	for _, m := range members {
		select {
		case at := <-m.changed:
			latencies = append(latencies, at.Sub(sentAt[m.household]))
		case err := <-m.closed:
			t.Fatalf("%s: closed before the change arrived: %v", m.uid, err)
		case <-deadline:
			t.Fatalf("%s: the change did not arrive (%d / %d arrived)", m.uid, len(latencies), len(members))
		}
	}
	p50, p95, maxD := stats(latencies)
	t.Logf("書き込みから届くまで（%d 本）：p50 %v・p95 %v・最大 %v（目標 最大 %v 以内）", len(latencies), p50, p95, maxD, deliveryTarget)
	if maxD > deliveryTarget {
		t.Errorf("max delivery = %v, want <= %v", maxD, deliveryTarget)
	}
}

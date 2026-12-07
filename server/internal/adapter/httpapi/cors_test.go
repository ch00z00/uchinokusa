package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
)

const allowedOrigin = "http://localhost:8081"

func newCORSRouter(t *testing.T, origins ...string) http.Handler {
	t.Helper()

	return httpapi.NewRouter(httpapi.Deps{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Verifier:       &fakeVerifier{},
		Accounts:       &fakeAccounts{},
		AllowedOrigins: origins,
	})
}

// preflight は、ブラウザが Authorization ヘッダーつきのリクエストの前に送る、事前確認のリクエストを作る。
func preflight(origin, method string) *http.Request {
	req := httptest.NewRequest(http.MethodOptions, "/v1/me", nil)
	req.Header.Set("Origin", origin)
	req.Header.Set("Access-Control-Request-Method", method)
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	return req
}

func TestCORS_PreflightFromAllowedOrigin(t *testing.T) {
	t.Parallel()

	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			// 事前確認には ID トークンがつかないので、認証より前で答える
			newCORSRouter(t, allowedOrigin).ServeHTTP(rec, preflight(allowedOrigin, method))

			if rec.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204", rec.Code)
			}
			h := rec.Header()
			if got := h.Get("Access-Control-Allow-Origin"); got != allowedOrigin {
				t.Errorf("Allow-Origin = %q, want %q", got, allowedOrigin)
			}
			if got := h.Get("Access-Control-Allow-Methods"); !strings.Contains(got, method) {
				t.Errorf("Allow-Methods = %q, want to contain %s", got, method)
			}
			for _, header := range []string{"Authorization", "Content-Type"} {
				if got := h.Get("Access-Control-Allow-Headers"); !strings.Contains(got, header) {
					t.Errorf("Allow-Headers = %q, want to contain %s", got, header)
				}
			}
			if got := h.Get("Access-Control-Max-Age"); got == "" {
				t.Error("Max-Age is empty, want the preflight to be cached")
			}
			if got := h.Values("Vary"); !containsValue(got, "Origin") {
				t.Errorf("Vary = %q, want to contain Origin", got)
			}
		})
	}
}

func TestCORS_ResponseToAllowedOrigin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "成功", path: "/healthz", wantStatus: http.StatusOK},
		// エラーのレスポンスにも付けないと、ブラウザがアプリにエラーの中身（401 など）を渡さない
		{name: "認証のエラー", path: "/v1/me", wantStatus: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Header.Set("Origin", allowedOrigin)
			rec := httptest.NewRecorder()
			newCORSRouter(t, allowedOrigin).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
				t.Errorf("Allow-Origin = %q, want %q", got, allowedOrigin)
			}
			// アプリが自分のログとサーバーのログを突き合わせられるように、リクエスト ID を読めるようにする
			if got := rec.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(got, "X-Request-Id") {
				t.Errorf("Expose-Headers = %q, want to contain X-Request-Id", got)
			}
			if got := rec.Header().Values("Vary"); !containsValue(got, "Origin") {
				t.Errorf("Vary = %q, want to contain Origin", got)
			}
		})
	}
}

func TestCORS_NotAllowed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		origins []string
		origin  string
	}{
		{name: "許可していないオリジン", origins: []string{allowedOrigin}, origin: "https://evil.example"},
		// 前方一致などで許可しない（ポートやスキームが違えば別のオリジン）
		{name: "ポートが違う", origins: []string{allowedOrigin}, origin: "http://localhost:8082"},
		// 本番（ALLOWED_ORIGINS が空）では、今までどおり何も許可しない
		{name: "許可するオリジンがない", origins: nil, origin: allowedOrigin},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			newCORSRouter(t, tt.origins...).ServeHTTP(rec, preflight(tt.origin, http.MethodGet))

			if rec.Code == http.StatusNoContent {
				t.Errorf("status = 204, want the preflight not to be accepted")
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("Allow-Origin = %q, want empty", got)
			}
		})
	}
}

func TestCORS_WithoutOrigin(t *testing.T) {
	t.Parallel()

	// スマホのアプリはブラウザではないので Origin を送らない。CORS のヘッダーは付けない
	rec := httptest.NewRecorder()
	newCORSRouter(t, allowedOrigin).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Allow-Origin = %q, want empty", got)
	}
}

func containsValue(values []string, want string) bool {
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), want) {
				return true
			}
		}
	}
	return false
}

package httpapi_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"testing"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
	"github.com/ch00z00/uchinokusa/server/internal/logging"
)

// 天気の機能のエンドポイントは、API 定義だけを先に追加した（weather-advice のタスク 1.1）。
// 実装ができるまでは、認証したうえで 501（not_implemented）を返す。
func TestWeatherEndpointsNotImplementedYet(t *testing.T) {
	t.Parallel()

	logger := slog.New(logging.NewHandler(&bytes.Buffer{}, slog.LevelInfo))
	router := httpapi.NewRouter(httpapi.Deps{Logger: logger, Verifier: fakeVerifier{}, Accounts: &fakeAccounts{}})
	location := "/v1/households/" + testHousehold.ID.String() + "/location"

	tests := []struct {
		name, method, path, body string
	}{
		{"世帯の位置の設定", http.MethodPut, location, `{"latitude":35.64,"longitude":139.65,"label":"東京都 世田谷区"}`},
		{"世帯の位置の解除", http.MethodDelete, location, ""},
		{"地名の検索", http.MethodGet, "/v1/places?q=" + "%E4%B8%96%E7%94%B0%E8%B0%B7", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name+"は、実装ができるまで 501 を返す", func(t *testing.T) {
			t.Parallel()
			rec := serve(t, router, tt.method, tt.path, "Bearer "+validToken, tt.body)
			if rec.Code != http.StatusNotImplemented {
				t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
			}
			if got := decode[struct{ Code string }](t, rec); got.Code != "not_implemented" {
				t.Errorf("code = %q", got.Code)
			}
		})
		t.Run(tt.name+"も、ID トークンがなければ 401 を返す", func(t *testing.T) {
			t.Parallel()
			rec := serve(t, router, tt.method, tt.path, "", tt.body)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
			}
		})
	}
}

package httpapi

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// CORS で許可する内容。アプリ（Expo の web）が使うものだけを許可する。
var (
	corsAllowedMethods = strings.Join([]string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}, ", ")
	corsAllowedHeaders = strings.Join([]string{"Authorization", "Content-Type", requestIDHeader}, ", ")
	// corsMaxAge は、ブラウザが事前確認の結果を使い回してよい秒数である（リクエストのたびに事前確認を送らせない）
	corsMaxAge = strconv.Itoa(10 * 60)
)

// withCORS は、許可したオリジンのブラウザから API を呼べるようにする（docs/decisions/0036）。
// スマホのアプリはブラウザではないので CORS は関係せず、開発中にブラウザで画面を確かめるためのもの。
// origins が空なら何もしない。オリジンは完全一致で比べる（スキーム・ホスト・ポートのどれかが違えば別のオリジン）。
// ID トークンは Authorization ヘッダーで送り、Cookie は使わないので、Allow-Credentials は付けない。
func withCORS(origins []string, next http.Handler) http.Handler {
	if len(origins) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		// オリジンによってレスポンスのヘッダーが変わるので、キャッシュがオリジンをまたいで使い回さないようにする
		w.Header().Add("Vary", "Origin")
		if !slices.Contains(origins, origin) {
			// ヘッダーを付けなければ、ブラウザがレスポンスをアプリに渡さない
			next.ServeHTTP(w, r)
			return
		}

		h := w.Header()
		h.Set("Access-Control-Allow-Origin", origin)
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			// 事前確認には ID トークンがつかないので、認証やルーティングより前で答える
			h.Set("Access-Control-Allow-Methods", corsAllowedMethods)
			h.Set("Access-Control-Allow-Headers", corsAllowedHeaders)
			h.Set("Access-Control-Max-Age", corsMaxAge)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.Set("Access-Control-Expose-Headers", requestIDHeader)
		next.ServeHTTP(w, r)
	})
}

package httpapi_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/logging"
)

var testHousehold = domain.HouseholdWithRole{
	Household: domain.Household{
		ID:            uuid.MustParse("01920000-0000-7000-8000-0000000000a1"),
		Name:          "自宅",
		Region:        domain.Region{Prefecture: "東京都"},
		TimeZone:      "Asia/Tokyo",
		Hemisphere:    domain.HemisphereNorth,
		WeatherStatus: domain.WeatherRegionIncomplete,
		CreatedAt:     time.Date(2026, 11, 1, 10, 0, 0, 0, time.FixedZone("JST", 9*60*60)),
	},
	Role: domain.RoleOwner,
}

// fakeHouseholdService は、app.HouseholdService の偽物である。
// testHousehold のオーナーは testUser だけで、ほかの世帯は見つからないものとして振る舞う。
type fakeHouseholdService struct {
	list    []domain.HouseholdWithRole
	deleted []uuid.UUID
}

func (f *fakeHouseholdService) Create(_ context.Context, _ uuid.UUID, name string, prefecture, city *string) (domain.HouseholdWithRole, error) {
	in, err := domain.NewHouseholdInput(name, prefecture, city)
	if err != nil {
		return domain.HouseholdWithRole{}, err
	}
	h := testHousehold
	h.Name, h.Region = in.Name, in.Region
	return h, nil
}

func (f *fakeHouseholdService) List(_ context.Context, _ uuid.UUID) ([]domain.HouseholdWithRole, error) {
	return f.list, nil
}

func (f *fakeHouseholdService) Update(_ context.Context, userID, householdID uuid.UUID, name, _, _ *string) (domain.HouseholdWithRole, error) {
	if userID != testUser.ID || householdID != testHousehold.ID {
		return domain.HouseholdWithRole{}, domain.ErrNotFound
	}
	h := testHousehold
	if name != nil {
		h.Name = *name
	}
	return h, nil
}

func (f *fakeHouseholdService) Delete(_ context.Context, userID, householdID uuid.UUID) error {
	if userID != testUser.ID || householdID != testHousehold.ID {
		return domain.ErrNotFound
	}
	f.deleted = append(f.deleted, householdID)
	return nil
}

func newHouseholdRouter(t *testing.T, households *fakeHouseholdService) http.Handler {
	t.Helper()
	logger := slog.New(logging.NewHandler(&bytes.Buffer{}, slog.LevelInfo))
	return httpapi.NewRouter(httpapi.Deps{Logger: logger, Verifier: fakeVerifier{}, Accounts: &fakeAccounts{}, Households: households})
}

type householdBody struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Role             string  `json:"role"`
	RegionPrefecture *string `json:"regionPrefecture"`
	RegionCity       *string `json:"regionCity"`
	TimeZone         string  `json:"timeZone"`
	Hemisphere       string  `json:"hemisphere"`
	WeatherStatus    string  `json:"weatherStatus"`
	Location         *struct {
		Label string `json:"label"`
	} `json:"location"`
	WinterSeason *bool  `json:"winterSeason"`
	CreatedAt    string `json:"createdAt"`
}

func TestCreateHousehold(t *testing.T) {
	t.Parallel()

	t.Run("作成した世帯を 201 で返す", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{}), http.MethodPost, "/v1/households", "Bearer "+validToken,
			`{"name": "実家", "regionPrefecture": "長野県"}`)

		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
		}
		got := decode[householdBody](t, rec)
		if got.Name != "実家" || got.Role != "owner" || got.RegionPrefecture == nil || *got.RegionPrefecture != "長野県" {
			t.Errorf("body = %+v", got)
		}
		// 未設定の地域は、項目ごと省く（null や空文字にしない）
		if got.RegionCity != nil {
			t.Errorf("regionCity = %q, want omitted", *got.RegionCity)
		}
		if got.CreatedAt != "2026-11-01T01:00:00Z" {
			t.Errorf("createdAt = %s, want UTC", got.CreatedAt)
		}
	})

	t.Run("名前が空なら 422", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{}), http.MethodPost, "/v1/households", "Bearer "+validToken, `{"name": ""}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422", rec.Code)
		}
		if got := decode[errorBody](t, rec); got.Fields["name"] != "required" {
			t.Errorf("fields = %v", got.Fields)
		}
	})
}

// 世帯の天気の状態は、保存した状態をそのまま返す。地名は、天気を使っている（active）ときだけ、地域からつくって返す。
// 座標は返さない（weather-advice 設計の判断2）。
func TestHouseholdWeatherStatus(t *testing.T) {
	t.Parallel()

	setagaya := domain.Region{Prefecture: "東京都", City: "世田谷区"}
	for _, tc := range []struct {
		name      string
		status    domain.WeatherStatus
		point     *domain.GridPoint
		region    domain.Region
		wantLabel string // 空なら location がない
	}{
		{"天気を使っている", domain.WeatherActive, &domain.GridPoint{Lat: 35.6, Lon: 139.6}, setagaya, "東京都 世田谷区"},
		{"引き直しを待っている", domain.WeatherPending, nil, setagaya, ""},
		{"市区町村が見つからない", domain.WeatherPlaceNotFound, nil, domain.Region{Prefecture: "東京都", City: "せたがや"}, ""},
		{"市区町村が未設定", domain.WeatherRegionIncomplete, nil, domain.Region{Prefecture: "東京都"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := testHousehold
			h.Region, h.WeatherStatus, h.WeatherPoint = tc.region, tc.status, tc.point
			rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{list: []domain.HouseholdWithRole{h}}),
				http.MethodGet, "/v1/households", "Bearer "+validToken, "")
			got := decode[struct{ Households []householdBody }](t, rec).Households
			if len(got) != 1 {
				t.Fatalf("households = %+v", got)
			}
			if got[0].WeatherStatus != string(tc.status) {
				t.Errorf("weatherStatus = %q, want %q", got[0].WeatherStatus, tc.status)
			}
			switch {
			case tc.wantLabel == "" && got[0].Location != nil:
				t.Errorf("location = %+v, want omitted", got[0].Location)
			case tc.wantLabel != "" && (got[0].Location == nil || got[0].Location.Label != tc.wantLabel):
				t.Errorf("location = %+v, want label %q", got[0].Location, tc.wantLabel)
			}
			if strings.Contains(rec.Body.String(), "139.6") {
				t.Errorf("body contains the coordinates: %s", rec.Body.String())
			}
		})
	}
}

// winterSeason は、応答を作るときの、世帯のタイムゾーンの今日が冬の期間かである（weather-advice 要件11-6）。
// 招待に参加したときの世帯の応答にも入れる。
func TestHouseholdWinterSeason(t *testing.T) {
	t.Parallel()
	logger := slog.New(logging.NewHandler(&bytes.Buffer{}, slog.LevelInfo))
	dec1JST := time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC) // 日本時間の 2026-12-01 00:00
	south := testHousehold
	south.Hemisphere = domain.HemisphereSouth
	for _, tc := range []struct {
		name            string
		now             time.Time
		north, southern bool
	}{
		{"日本時間の12月1日は、北半球の世帯だけ冬", dec1JST, true, false},
		{"日本時間の11月30日の終わりは、どちらも冬ではない", dec1JST.Add(-time.Second), false, false},
		{"7月は、南半球の世帯だけ冬", time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			router := httpapi.NewRouter(httpapi.Deps{Logger: logger, Verifier: fakeVerifier{}, Accounts: &fakeAccounts{},
				Households:  &fakeHouseholdService{list: []domain.HouseholdWithRole{testHousehold, south}},
				Invitations: &fakeInvitationService{},
				Now:         func() time.Time { return tc.now }})
			got := decode[struct{ Households []householdBody }](t, serve(t, router, http.MethodGet, "/v1/households", "Bearer "+validToken, "")).Households
			if len(got) != 2 || got[0].WinterSeason == nil || *got[0].WinterSeason != tc.north || got[1].WinterSeason == nil || *got[1].WinterSeason != tc.southern {
				t.Fatalf("households = %+v", got)
			}
			accepted := decode[householdBody](t, serve(t, router, http.MethodPost, "/v1/invitations/K7MP2QXA/accept", "Bearer "+validToken, ""))
			if accepted.WinterSeason == nil || *accepted.WinterSeason != tc.north {
				t.Errorf("accepted household winterSeason = %v, want %v", accepted.WinterSeason, tc.north)
			}
		})
	}
}

func TestListHouseholds(t *testing.T) {
	t.Parallel()

	t.Run("所属する世帯をロールとともに返す", func(t *testing.T) {
		t.Parallel()
		parents := testHousehold
		parents.ID, parents.Name, parents.Role, parents.Region = uuid.Must(uuid.NewV7()), "実家", domain.RoleViewer, domain.Region{}
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{list: []domain.HouseholdWithRole{testHousehold, parents}}),
			http.MethodGet, "/v1/households", "Bearer "+validToken, "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		got := decode[struct{ Households []householdBody }](t, rec).Households
		if len(got) != 2 || got[0].Role != "owner" || got[1].Name != "実家" || got[1].Role != "viewer" {
			t.Errorf("households = %+v", got)
		}
	})

	t.Run("どこにも所属していなければ、空の配列（null ではない）", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{list: []domain.HouseholdWithRole{}}), http.MethodGet, "/v1/households", "Bearer "+validToken, "")
		if body := rec.Body.String(); body != "{\"households\":[]}\n" {
			t.Errorf("body = %q", body)
		}
	})
}

func TestUpdateHousehold(t *testing.T) {
	t.Parallel()

	t.Run("変更後の世帯を返す", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{}), http.MethodPatch, "/v1/households/"+testHousehold.ID.String(), "Bearer "+validToken, `{"name": "わが家"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if got := decode[householdBody](t, rec); got.Name != "わが家" {
			t.Errorf("name = %s", got.Name)
		}
	})

	t.Run("所属していない世帯は 404", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{}), http.MethodPatch, "/v1/households/"+uuid.Must(uuid.NewV7()).String(), "Bearer "+validToken, `{"name": "x"}`)
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})
}

func TestDeleteHousehold(t *testing.T) {
	t.Parallel()

	t.Run("削除したら 204", func(t *testing.T) {
		t.Parallel()
		households := &fakeHouseholdService{}
		rec := serve(t, newHouseholdRouter(t, households), http.MethodDelete, "/v1/households/"+testHousehold.ID.String(), "Bearer "+validToken, "")
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204 (%s)", rec.Code, rec.Body.String())
		}
		if len(households.deleted) != 1 {
			t.Errorf("deleted = %v", households.deleted)
		}
	})

	t.Run("ID が UUID でなければ 400", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newHouseholdRouter(t, &fakeHouseholdService{}), http.MethodDelete, "/v1/households/home", "Bearer "+validToken, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", rec.Code)
		}
	})
}

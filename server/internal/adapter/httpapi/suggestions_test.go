package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/httpapi"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
	"github.com/ch00z00/uchinokusa/server/internal/logging"
)

var testSuggestion = domain.Suggestion{
	ID:           uuid.MustParse("01920000-0000-7000-8000-0000000000b2"),
	PlantID:      testPlant.ID,
	ProviderID:   "repotting.v1",
	Kind:         domain.SuggestionDo,
	Action:       domain.SuggestionCreateTask,
	TaskKind:     domain.CareRepotting,
	ProposedDate: civil.Date{Year: 2027, Month: 5, Day: 1},
	MessageKey:   "repotting.initial",
	ReasonKey:    "repotting.initial.reason",
	ReasonParams: json.RawMessage(`{"species":"モンステラ"}`),
	ValidFrom:    civil.Date{Year: 2026, Month: 11, Day: 6},
	Status:       domain.SuggestionPending,
}

// fakeSuggestionService は、app.SuggestionService の偽物である。受け取った日付を記録する。
type fakeSuggestionService struct {
	dates     []*string
	accepted  []domain.AcceptInput
	dismissed []domain.DismissInput
}

func (f *fakeSuggestionService) List(_ context.Context, _, _ uuid.UUID, date *string) ([]domain.Suggestion, error) {
	f.dates = append(f.dates, date)
	return []domain.Suggestion{testSuggestion}, nil
}

func (f *fakeSuggestionService) Accept(_ context.Context, _, id uuid.UUID, in domain.AcceptInput) (domain.Suggestion, domain.CareTask, error) {
	f.accepted = append(f.accepted, in)
	if id == groupedSuggestionID {
		return domain.Suggestion{}, domain.CareTask{}, &domain.ConflictError{Code: domain.ConflictNotAcceptable}
	}
	if id != testSuggestion.ID {
		return domain.Suggestion{}, domain.CareTask{}, &domain.ConflictError{Code: domain.ConflictAlreadyResponded}
	}
	s := testSuggestion
	s.Status, s.RespondedAt = domain.SuggestionAccepted, time.Date(2026, 11, 6, 9, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	return s, testTask, nil
}

func (f *fakeSuggestionService) Dismiss(_ context.Context, _, id uuid.UUID, in domain.DismissInput) (domain.Suggestion, error) {
	f.dismissed = append(f.dismissed, in)
	if id == winterSuggestionID {
		if !in.MuteThisSeason {
			return domain.Suggestion{}, &domain.ValidationError{Fields: map[string]string{"muteThisSeason": "invalid"}}
		}
		return domain.Suggestion{ID: id, GroupKey: domain.GroupWinterIndoor, Kind: domain.SuggestionDo, Action: domain.SuggestionInfo,
			ValidFrom: civil.Date{Year: 2026, Month: 12, Day: 24}, Status: domain.SuggestionPending}, nil
	}
	if id != testSuggestion.ID {
		return domain.Suggestion{}, &domain.ConflictError{Code: domain.ConflictSuggestionExpired}
	}
	s := testSuggestion
	s.Status = domain.SuggestionDismissed
	return s, nil
}

func newSuggestionRouter(t *testing.T, svc *fakeSuggestionService) http.Handler {
	t.Helper()
	logger := slog.New(logging.NewHandler(&bytes.Buffer{}, slog.LevelInfo))
	return httpapi.NewRouter(httpapi.Deps{Logger: logger, Verifier: fakeVerifier{}, Accounts: &fakeAccounts{}, Suggestions: svc})
}

const wantSuggestionJSON = `{"action":"create_task","id":"01920000-0000-7000-8000-0000000000b2","kind":"do","messageKey":"repotting.initial","messageParams":{},"mutableForSeason":false,` +
	`"plantId":"01920000-0000-7000-8000-0000000000d1","proposedDate":"2027-05-01","providerId":"repotting.v1","reasonKey":"repotting.initial.reason",` +
	`"reasonParams":{"species":"モンステラ"},"status":"pending","taskKind":"repotting","validFrom":"2026-11-06"}`

func TestListSuggestions(t *testing.T) {
	t.Parallel()
	svc := &fakeSuggestionService{}
	rec := serve(t, newSuggestionRouter(t, svc), http.MethodGet, "/v1/households/"+testHousehold.ID.String()+"/suggestions?date=2026-11-06", "Bearer "+validToken, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	if got := canonicalJSON(t, rec.Body.Bytes()); got != `{"suggestions":[`+wantSuggestionJSON+`]}` {
		t.Errorf("body = %s", got)
	}
	if d := svc.dates[0]; d == nil || *d != "2026-11-06" {
		t.Errorf("date = %v", d)
	}
}

func TestAcceptSuggestion(t *testing.T) {
	t.Parallel()

	t.Run("採用した提案と、作ったタスクを返す", func(t *testing.T) {
		t.Parallel()
		svc := &fakeSuggestionService{}
		rec := serve(t, newSuggestionRouter(t, svc), http.MethodPost, "/v1/suggestions/"+testSuggestion.ID.String()+"/accept", "Bearer "+validToken, `{"date":"2027-05-10"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		got := decode[struct {
			Suggestion struct{ Status, RespondedAt string }
			Task       *struct{ Id uuid.UUID }
		}](t, rec)
		if got.Suggestion.Status != "accepted" || got.Suggestion.RespondedAt != "2026-11-06T00:00:00Z" || got.Task == nil || got.Task.Id != testTask.ID {
			t.Errorf("body = %s", rec.Body.String())
		}
		if d := svc.accepted[0].Date; d == nil || *d != "2027-05-10" {
			t.Errorf("date = %v", d)
		}
	})

	t.Run("本文を省いてもよい", func(t *testing.T) {
		t.Parallel()
		svc := &fakeSuggestionService{}
		rec := serve(t, newSuggestionRouter(t, svc), http.MethodPost, "/v1/suggestions/"+testSuggestion.ID.String()+"/accept", "Bearer "+validToken, "")
		if rec.Code != http.StatusOK || svc.accepted[0].Date != nil {
			t.Errorf("status = %d (%s), input = %+v", rec.Code, rec.Body.String(), svc.accepted)
		}
	})

	t.Run("答えた提案は 409 already_responded", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newSuggestionRouter(t, &fakeSuggestionService{}), http.MethodPost, "/v1/suggestions/"+uuid.Must(uuid.NewV7()).String()+"/accept", "Bearer "+validToken, "")
		if got := decode[struct{ Code string }](t, rec); rec.Code != http.StatusConflict || got.Code != "already_responded" {
			t.Errorf("status = %d (%s)", rec.Code, rec.Body.String())
		}
	})
}

func TestDismissSuggestion(t *testing.T) {
	t.Parallel()

	t.Run("見送った提案を返す", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newSuggestionRouter(t, &fakeSuggestionService{}), http.MethodPost, "/v1/suggestions/"+testSuggestion.ID.String()+"/dismiss", "Bearer "+validToken, "")
		if got := decode[struct{ Status string }](t, rec); rec.Code != http.StatusOK || got.Status != "dismissed" {
			t.Errorf("status = %d (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("有効期間を過ぎた提案は 409 suggestion_expired", func(t *testing.T) {
		t.Parallel()
		rec := serve(t, newSuggestionRouter(t, &fakeSuggestionService{}), http.MethodPost, "/v1/suggestions/"+uuid.Must(uuid.NewV7()).String()+"/dismiss", "Bearer "+validToken, "")
		if got := decode[struct{ Code string }](t, rec); rec.Code != http.StatusConflict || got.Code != "suggestion_expired" {
			t.Errorf("status = %d (%s)", rec.Code, rec.Body.String())
		}
	})
}

// winterSuggestionID は、冬の警告の ID である。偽物のサービスは、「この冬は再表示しない」なしの見送りを入力の誤りにする
// （本物の決まりではなく、本文が届いたことと、入力の誤りの変換を確かめるため）。
var winterSuggestionID = uuid.MustParse("01920000-0000-7000-8000-0000000000ba")

// 見送りの本文の muteThisSeason を受け取り、冬の警告には mutableForSeason を true で返す（weather-advice 要件10-7）。
// 本文は任意で、なければ選ばなかったものとする。
func TestDismissSuggestion_MuteThisSeason(t *testing.T) {
	t.Parallel()
	svc := &fakeSuggestionService{}
	router := newSuggestionRouter(t, svc)
	url := "/v1/suggestions/" + winterSuggestionID.String() + "/dismiss"

	rec := serve(t, router, http.MethodPost, url, "Bearer "+validToken, `{"muteThisSeason": true}`)
	got := decode[struct {
		MutableForSeason *bool `json:"mutableForSeason"`
		GroupKey         *string
	}](t, rec)
	if rec.Code != http.StatusOK || got.MutableForSeason == nil || !*got.MutableForSeason {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}

	rec = serve(t, router, http.MethodPost, url, "Bearer "+validToken, "")
	if e := decode[errorBody](t, rec); rec.Code != http.StatusUnprocessableEntity || e.Fields["muteThisSeason"] != "invalid" {
		t.Errorf("without body: status = %d (%s)", rec.Code, rec.Body.String())
	}
	if want := []domain.DismissInput{{MuteThisSeason: true}, {}}; !slices.Equal(svc.dismissed, want) {
		t.Errorf("dismissed = %+v, want %+v", svc.dismissed, want)
	}
}

// groupedSuggestionID は、まとめた助言の ID である。偽物のサービスは、採用を not_acceptable にする（weather-advice 要件11-2）。
var groupedSuggestionID = uuid.MustParse("01920000-0000-7000-8000-0000000000b9")

func TestAcceptSuggestion_Grouped(t *testing.T) {
	t.Parallel()
	rec := serve(t, newSuggestionRouter(t, &fakeSuggestionService{}), http.MethodPost, "/v1/suggestions/"+groupedSuggestionID.String()+"/accept", "Bearer "+validToken, "")
	if got := decode[struct{ Code string }](t, rec); rec.Code != http.StatusConflict || got.Code != "not_acceptable" {
		t.Errorf("status = %d (%s)", rec.Code, rec.Body.String())
	}
}

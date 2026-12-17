package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/app"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// fakeProvider は、app.WeatherProvider の偽物である。ResolvePlace の結果を決め、呼ばれた地域を記録する。
type fakeProvider struct {
	point    domain.GridPoint
	found    bool
	err      error
	block    bool // ctx が終わるまで返さない
	resolved []domain.Region
}

func (p *fakeProvider) Name() string { return "fake" }

func (p *fakeProvider) Forecasts(context.Context, []domain.GridPoint, int) ([]domain.Forecast, []domain.GridPoint, error) {
	return nil, nil, nil
}

func (p *fakeProvider) ResolvePlace(ctx context.Context, region domain.Region) (domain.GridPoint, bool, error) {
	p.resolved = append(p.resolved, region)
	if p.block {
		<-ctx.Done()
		return domain.GridPoint{}, false, ctx.Err()
	}
	return p.point, p.found, p.err
}

// fakeWeatherPlaces は、app.HouseholdWeatherRepository の偽物である。
type fakeWeatherPlaces struct {
	stale bool // true なら、地域が変わったとして書かない
	err   error
	calls []setWeatherPlaceCall
}

type setWeatherPlaceCall struct {
	id     uuid.UUID
	region domain.Region
	status domain.WeatherStatus
	point  *domain.GridPoint
}

func (f *fakeWeatherPlaces) SetWeatherPlace(_ context.Context, id uuid.UUID, region domain.Region, status domain.WeatherStatus, point *domain.GridPoint) (domain.Household, bool, error) {
	f.calls = append(f.calls, setWeatherPlaceCall{id, region, status, point})
	if f.err != nil {
		return domain.Household{}, false, f.err
	}
	if f.stale {
		return domain.Household{}, false, nil
	}
	return domain.Household{ID: id, Region: region, WeatherStatus: status, WeatherPoint: point}, true, nil
}

var discardLogger = slog.New(slog.NewTextHandler(io.Discard, nil))

func pendingHousehold() domain.Household {
	return domain.Household{
		ID: uuid.Must(uuid.NewV7()), Name: "自宅",
		Region:        domain.Region{Prefecture: "東京都", City: "世田谷区"},
		WeatherStatus: domain.WeatherPending,
	}
}

func TestHouseholdPlaceResolver_Resolve(t *testing.T) {
	t.Parallel()
	setagaya := domain.GridPoint{Lat: 35.6, Lon: 139.6}

	tests := []struct {
		name       string
		provider   *fakeProvider
		repo       *fakeWeatherPlaces
		wantCall   *setWeatherPlaceCall // nil なら保存しない
		wantStatus domain.WeatherStatus
		wantPoint  *domain.GridPoint
	}{
		{
			name:       "見つかれば、位置を保存して天気を使う",
			provider:   &fakeProvider{point: setagaya, found: true},
			repo:       &fakeWeatherPlaces{},
			wantCall:   &setWeatherPlaceCall{status: domain.WeatherActive, point: &setagaya},
			wantStatus: domain.WeatherActive, wantPoint: &setagaya,
		},
		{
			name:       "見つからなければ、見つからないと保存する",
			provider:   &fakeProvider{},
			repo:       &fakeWeatherPlaces{},
			wantCall:   &setWeatherPlaceCall{status: domain.WeatherPlaceNotFound},
			wantStatus: domain.WeatherPlaceNotFound,
		},
		{
			name:       "問い合わせられなければ、保存せず pending のまま（あとで引き直す）",
			provider:   &fakeProvider{err: errors.New("status 503")},
			repo:       &fakeWeatherPlaces{},
			wantStatus: domain.WeatherPending,
		},
		{
			name:       "引き当ての間に地域が変わっていたら、古い結果を返さない",
			provider:   &fakeProvider{point: setagaya, found: true},
			repo:       &fakeWeatherPlaces{stale: true},
			wantCall:   &setWeatherPlaceCall{status: domain.WeatherActive, point: &setagaya},
			wantStatus: domain.WeatherPending,
		},
		{
			name:       "保存に失敗しても、エラーにしない（世帯の保存は成功のまま）",
			provider:   &fakeProvider{point: setagaya, found: true},
			repo:       &fakeWeatherPlaces{err: errors.New("db down")},
			wantCall:   &setWeatherPlaceCall{status: domain.WeatherActive, point: &setagaya},
			wantStatus: domain.WeatherPending,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := pendingHousehold()
			r := app.NewHouseholdPlaceResolver(tt.repo, tt.provider, discardLogger)
			got := r.Resolve(t.Context(), h)

			if len(tt.provider.resolved) != 1 || tt.provider.resolved[0] != h.Region {
				t.Errorf("resolved = %v, want [%v]", tt.provider.resolved, h.Region)
			}
			if tt.wantCall == nil {
				if len(tt.repo.calls) != 0 {
					t.Errorf("SetWeatherPlace calls = %+v, want none", tt.repo.calls)
				}
			} else {
				// 引き当てを始めたときの地域を渡す（いまの地域と比べて、古い結果で上書きしないため）
				want := *tt.wantCall
				want.id, want.region = h.ID, h.Region
				if len(tt.repo.calls) != 1 || !sameCall(tt.repo.calls[0], want) {
					t.Errorf("SetWeatherPlace calls = %+v, want [%+v]", tt.repo.calls, want)
				}
			}
			if got.ID != h.ID || got.WeatherStatus != tt.wantStatus || !samePoint(got.WeatherPoint, tt.wantPoint) {
				t.Errorf("Resolve() = %+v, want status %q point %v", got, tt.wantStatus, tt.wantPoint)
			}
		})
	}
}

func TestHouseholdPlaceResolver_SkipsUnlessPending(t *testing.T) {
	t.Parallel()
	for _, status := range []domain.WeatherStatus{domain.WeatherActive, domain.WeatherPlaceNotFound, domain.WeatherRegionIncomplete} {
		p, repo := &fakeProvider{found: true}, &fakeWeatherPlaces{}
		h := pendingHousehold()
		h.WeatherStatus = status
		got := app.NewHouseholdPlaceResolver(repo, p, discardLogger).Resolve(t.Context(), h)
		if len(p.resolved) != 0 || len(repo.calls) != 0 || got.WeatherStatus != status {
			t.Errorf("%s: resolved = %v, calls = %v, got %q", status, p.resolved, repo.calls, got.WeatherStatus)
		}
	}
}

// 提供元が応えなくても、待ちすぎずに世帯を返す（世帯の保存の応答を遅らせない）。
func TestHouseholdPlaceResolver_Timeout(t *testing.T) {
	t.Parallel()
	p, repo := &fakeProvider{block: true}, &fakeWeatherPlaces{}
	r := app.NewHouseholdPlaceResolver(repo, p, discardLogger)
	r.Timeout = 50 * time.Millisecond

	start := time.Now()
	got := r.Resolve(t.Context(), pendingHousehold())
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Resolve took %v", elapsed)
	}
	if got.WeatherStatus != domain.WeatherPending || len(repo.calls) != 0 {
		t.Errorf("got %q, calls = %v, want pending and no save", got.WeatherStatus, repo.calls)
	}
}

func TestNewHouseholdPlaceResolver_DefaultTimeout(t *testing.T) {
	t.Parallel()
	r := app.NewHouseholdPlaceResolver(&fakeWeatherPlaces{}, &fakeProvider{}, discardLogger)
	if r.Timeout != 3*time.Second {
		t.Errorf("Timeout = %v, want 3s", r.Timeout)
	}
}

func sameCall(a, b setWeatherPlaceCall) bool {
	return a.id == b.id && a.region == b.region && a.status == b.status && samePoint(a.point, b.point)
}

func samePoint(a, b *domain.GridPoint) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

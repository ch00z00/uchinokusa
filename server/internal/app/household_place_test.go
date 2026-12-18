package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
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

	pending    []domain.Household // PendingWeather が返す世帯
	pendingErr error
	limits     []int
}

func (f *fakeWeatherPlaces) PendingWeather(_ context.Context, limit int) ([]domain.Household, error) {
	f.limits = append(f.limits, limit)
	return f.pending, f.pendingErr
}

// fakePointForecasts は、app.PointForecasts の偽物である。予報を取りに行った地点と、そのときの ctx の期限を記録する。
type fakePointForecasts struct {
	fetched   []domain.GridPoint
	deadlines []time.Duration
}

func (f *fakePointForecasts) FetchIfMissing(ctx context.Context, p domain.GridPoint) {
	f.fetched = append(f.fetched, p)
	if d, ok := ctx.Deadline(); ok {
		f.deadlines = append(f.deadlines, time.Until(d))
	}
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

// fakeWeatherAdvice は、app.WeatherAdvice の偽物である。呼ばれた順に記録する。
type fakeWeatherAdvice struct {
	calls []string // "retract:{世帯}"・"evaluate:{世帯}:{きっかけ}"
	// forecasts を渡すと、評価したときに、それまでに予報を取りに行った回数を記録する（取ってから評価するかを確かめる）
	forecasts     *fakePointForecasts
	fetchedBefore []int
}

func (f *fakeWeatherAdvice) EvaluateHousehold(_ context.Context, householdID uuid.UUID, trigger advisor.Trigger) {
	f.calls = append(f.calls, "evaluate:"+householdID.String()+":"+string(trigger))
	if f.forecasts != nil {
		f.fetchedBefore = append(f.fetchedBefore, len(f.forecasts.fetched))
	}
}

func (f *fakeWeatherAdvice) RetractWeatherAdvice(_ context.Context, householdID uuid.UUID) {
	f.calls = append(f.calls, "retract:"+householdID.String())
}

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
		wantFetch  bool // 位置が決まった直後に、その地点の予報を取りに行く
	}{
		{
			name:       "見つかれば、位置を保存して天気を使う",
			provider:   &fakeProvider{point: setagaya, found: true},
			repo:       &fakeWeatherPlaces{},
			wantCall:   &setWeatherPlaceCall{status: domain.WeatherActive, point: &setagaya},
			wantStatus: domain.WeatherActive, wantPoint: &setagaya,
			wantFetch: true,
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
			forecasts := &fakePointForecasts{}
			r := app.NewHouseholdPlaceResolver(tt.repo, tt.provider, forecasts, nil, discardLogger)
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
			if tt.wantFetch {
				if len(forecasts.fetched) != 1 || forecasts.fetched[0] != *tt.wantPoint {
					t.Errorf("fetched = %v, want [%v]", forecasts.fetched, *tt.wantPoint)
				}
				// 世帯の保存の応答を待たせすぎないよう、5秒で打ち切る
				if len(forecasts.deadlines) != 1 || forecasts.deadlines[0] > 5*time.Second || forecasts.deadlines[0] < 4*time.Second {
					t.Errorf("fetch deadlines = %v, want about 5s", forecasts.deadlines)
				}
			} else if len(forecasts.fetched) != 0 {
				t.Errorf("fetched = %v, want none", forecasts.fetched)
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
		got := app.NewHouseholdPlaceResolver(repo, p, nil, nil, discardLogger).Resolve(t.Context(), h)
		if len(p.resolved) != 0 || len(repo.calls) != 0 || got.WeatherStatus != status {
			t.Errorf("%s: resolved = %v, calls = %v, got %q", status, p.resolved, repo.calls, got.WeatherStatus)
		}
	}
}

// 提供元が応えなくても、待ちすぎずに世帯を返す（世帯の保存の応答を遅らせない）。
func TestHouseholdPlaceResolver_Timeout(t *testing.T) {
	t.Parallel()
	p, repo := &fakeProvider{block: true}, &fakeWeatherPlaces{}
	r := app.NewHouseholdPlaceResolver(repo, p, nil, nil, discardLogger)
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
	r := app.NewHouseholdPlaceResolver(&fakeWeatherPlaces{}, &fakeProvider{}, nil, nil, discardLogger)
	if r.Timeout != 3*time.Second || r.FetchTimeout != 5*time.Second {
		t.Errorf("Timeout = %v, FetchTimeout = %v, want 3s and 5s", r.Timeout, r.FetchTimeout)
	}
}

// 予報の取得をつながなくても（nil）、位置は引ける。
func TestHouseholdPlaceResolver_WithoutForecasts(t *testing.T) {
	t.Parallel()
	setagaya := domain.GridPoint{Lat: 35.6, Lon: 139.6}
	got := app.NewHouseholdPlaceResolver(&fakeWeatherPlaces{}, &fakeProvider{point: setagaya, found: true}, nil, nil, discardLogger).
		Resolve(t.Context(), pendingHousehold())
	if got.WeatherStatus != domain.WeatherActive {
		t.Errorf("Resolve() = %+v, want active", got)
	}
}

// 天気の取得のジョブが、引き直しを待っている世帯の位置を、上限つきで引く。
func TestHouseholdPlaceResolver_ResolvePending(t *testing.T) {
	t.Parallel()
	setagaya := domain.GridPoint{Lat: 35.6, Lon: 139.6}

	t.Run("上限までの世帯を引き、保存した数を返す。直後の予報の取得はしない（ジョブがまとめて取る）", func(t *testing.T) {
		t.Parallel()
		a, b := pendingHousehold(), pendingHousehold()
		repo := &fakeWeatherPlaces{pending: []domain.Household{a, b}}
		forecasts := &fakePointForecasts{}
		p := &fakeProvider{point: setagaya, found: true}
		got, err := app.NewHouseholdPlaceResolver(repo, p, forecasts, nil, discardLogger).ResolvePending(t.Context(), 100)
		if err != nil || got != (app.PlaceSummary{Resolved: 2}) {
			t.Errorf("ResolvePending() = %+v, %v", got, err)
		}
		if len(repo.limits) != 1 || repo.limits[0] != 100 {
			t.Errorf("limits = %v", repo.limits)
		}
		if len(repo.calls) != 2 || repo.calls[0].id != a.ID || repo.calls[1].id != b.ID {
			t.Errorf("SetWeatherPlace calls = %+v", repo.calls)
		}
		if len(forecasts.fetched) != 0 {
			t.Errorf("fetched = %v, want none", forecasts.fetched)
		}
	})

	t.Run("問い合わせられない世帯は失敗に数え、ほかの世帯を続ける", func(t *testing.T) {
		t.Parallel()
		repo := &fakeWeatherPlaces{pending: []domain.Household{pendingHousehold(), pendingHousehold()}}
		p := &fakeProvider{err: errors.New("status 503")}
		got, err := app.NewHouseholdPlaceResolver(repo, p, nil, nil, discardLogger).ResolvePending(t.Context(), 100)
		if err != nil || got != (app.PlaceSummary{Failed: 2}) || len(p.resolved) != 2 {
			t.Errorf("ResolvePending() = %+v, %v, resolved = %v", got, err, p.resolved)
		}
	})

	t.Run("見つからない世帯も、保存したと数える", func(t *testing.T) {
		t.Parallel()
		repo := &fakeWeatherPlaces{pending: []domain.Household{pendingHousehold()}}
		got, err := app.NewHouseholdPlaceResolver(repo, &fakeProvider{}, nil, nil, discardLogger).ResolvePending(t.Context(), 100)
		if err != nil || got != (app.PlaceSummary{Resolved: 1}) {
			t.Errorf("ResolvePending() = %+v, %v", got, err)
		}
	})

	t.Run("保存に失敗した世帯は失敗に数え、地域が変わっていた世帯は数えない", func(t *testing.T) {
		t.Parallel()
		failing := &fakeWeatherPlaces{pending: []domain.Household{pendingHousehold()}, err: errors.New("db down")}
		got, _ := app.NewHouseholdPlaceResolver(failing, &fakeProvider{found: true}, nil, nil, discardLogger).ResolvePending(t.Context(), 100)
		if got != (app.PlaceSummary{Failed: 1}) {
			t.Errorf("save failed: ResolvePending() = %+v", got)
		}
		stale := &fakeWeatherPlaces{pending: []domain.Household{pendingHousehold()}, stale: true}
		got, _ = app.NewHouseholdPlaceResolver(stale, &fakeProvider{found: true}, nil, nil, discardLogger).ResolvePending(t.Context(), 100)
		if got != (app.PlaceSummary{}) {
			t.Errorf("stale: ResolvePending() = %+v", got)
		}
	})

	t.Run("世帯を読めなければエラーにする", func(t *testing.T) {
		t.Parallel()
		repo := &fakeWeatherPlaces{pendingErr: errors.New("db down")}
		if _, err := app.NewHouseholdPlaceResolver(repo, &fakeProvider{}, nil, nil, discardLogger).ResolvePending(t.Context(), 100); err == nil {
			t.Error("err = nil")
		}
	})

	t.Run("ctx が終わったら、残りの世帯を引かずにやめる", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		repo := &fakeWeatherPlaces{pending: []domain.Household{pendingHousehold(), pendingHousehold()}}
		p := &fakeProvider{found: true}
		if _, err := app.NewHouseholdPlaceResolver(repo, p, nil, nil, discardLogger).ResolvePending(ctx, 100); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if len(p.resolved) != 0 {
			t.Errorf("resolved = %v, want none", p.resolved)
		}
	})
}

// 世帯の地点がない（地域が変わった・そろわない・見つからない）ときは、天気の助言を撤回する（weather-advice 要件1-5）。
// 地点が決まったら、予報を取ってから、世帯の植物を weather_updated で評価する（要件7-8）。
func TestHouseholdPlaceResolver_WeatherAdvice(t *testing.T) {
	t.Parallel()
	setagaya := domain.GridPoint{Lat: 35.6, Lon: 139.6}
	tests := []struct {
		name      string
		status    domain.WeatherStatus
		point     *domain.GridPoint // Resolve に渡す世帯の地点
		provider  *fakeProvider
		repo      *fakeWeatherPlaces
		wantCalls func(id string) []string
	}{
		{
			name: "地域が変わり、新しい地点が決まった：撤回してから、予報を取って評価する", status: domain.WeatherPending,
			provider: &fakeProvider{point: setagaya, found: true}, repo: &fakeWeatherPlaces{},
			wantCalls: func(id string) []string { return []string{"retract:" + id, "evaluate:" + id + ":weather_updated"} },
		},
		{
			name: "見つからない：撤回だけ", status: domain.WeatherPending,
			provider: &fakeProvider{}, repo: &fakeWeatherPlaces{},
			wantCalls: func(id string) []string { return []string{"retract:" + id} },
		},
		{
			name: "問い合わせられない：撤回だけ", status: domain.WeatherPending,
			provider: &fakeProvider{err: errors.New("status 503")}, repo: &fakeWeatherPlaces{},
			wantCalls: func(id string) []string { return []string{"retract:" + id} },
		},
		{
			name: "引き当ての間に地域が変わった：撤回だけ", status: domain.WeatherPending,
			provider: &fakeProvider{point: setagaya, found: true}, repo: &fakeWeatherPlaces{stale: true},
			wantCalls: func(id string) []string { return []string{"retract:" + id} },
		},
		{
			name: "地域がそろわない：撤回だけ", status: domain.WeatherRegionIncomplete,
			provider: &fakeProvider{}, repo: &fakeWeatherPlaces{},
			wantCalls: func(id string) []string { return []string{"retract:" + id} },
		},
		{
			name: "地点が決まったまま（名前だけ変えた）：何もしない", status: domain.WeatherActive, point: &setagaya,
			provider: &fakeProvider{}, repo: &fakeWeatherPlaces{},
			wantCalls: func(string) []string { return nil },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := pendingHousehold()
			h.WeatherStatus, h.WeatherPoint = tt.status, tt.point
			forecasts := &fakePointForecasts{}
			advice := &fakeWeatherAdvice{forecasts: forecasts}
			app.NewHouseholdPlaceResolver(tt.repo, tt.provider, forecasts, advice, discardLogger).Resolve(t.Context(), h)

			want := tt.wantCalls(h.ID.String())
			if !slices.Equal(advice.calls, want) {
				t.Errorf("calls = %v, want %v", advice.calls, want)
			}
			// 評価するのは、予報を取りに行ったあと
			for _, n := range advice.fetchedBefore {
				if n != 1 {
					t.Errorf("evaluated after %d fetches, want 1", n)
				}
			}
		})
	}
}

// ジョブで地点が決まった世帯も評価する。その地点の予報がすでにあり、変わらなければ、予報の更新では評価されないため。
func TestHouseholdPlaceResolver_ResolvePendingEvaluates(t *testing.T) {
	t.Parallel()
	setagaya := domain.GridPoint{Lat: 35.6, Lon: 139.6}
	a := pendingHousehold()
	advice := &fakeWeatherAdvice{}
	repo := &fakeWeatherPlaces{pending: []domain.Household{a}}
	if _, err := app.NewHouseholdPlaceResolver(repo, &fakeProvider{point: setagaya, found: true}, nil, advice, discardLogger).ResolvePending(t.Context(), 100); err != nil {
		t.Fatal(err)
	}
	// pending の世帯の天気の助言は、地域を変えたときに撤回してあるので、ここでは撤回しない
	if want := []string{"evaluate:" + a.ID.String() + ":weather_updated"}; !slices.Equal(advice.calls, want) {
		t.Errorf("calls = %v, want %v", advice.calls, want)
	}

	notFound := &fakeWeatherAdvice{}
	repo = &fakeWeatherPlaces{pending: []domain.Household{pendingHousehold()}}
	if _, err := app.NewHouseholdPlaceResolver(repo, &fakeProvider{}, nil, notFound, discardLogger).ResolvePending(t.Context(), 100); err != nil {
		t.Fatal(err)
	}
	if len(notFound.calls) != 0 {
		t.Errorf("not found: calls = %v, want none", notFound.calls)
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

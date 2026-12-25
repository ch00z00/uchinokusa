package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// SuggestionRepository は、提案の保存先と、プロバイダに渡す情報の読み出し先である（実装は adapter/postgres）。
type SuggestionRepository interface {
	// Subject は、植物と、その世帯・植物マスタ・置き場所・タスク・最近の記録を返す。植物がなければ domain.ErrNotFound を返す。
	Subject(ctx context.Context, plantID uuid.UUID) (advisor.Subject, error)
	// Save は、提案を保存する。世帯に同じ重複防止のキーの提案があれば（見送ったものも含む）、保存せず created を false にする。
	// ただし、撤回した（expired の）提案なら、未回答に戻して created を true にする。
	Save(ctx context.Context, s domain.Suggestion) (saved domain.Suggestion, created bool, err error)
	// Retract は、プロバイダの、タスクへの未回答の提案のうち、キーが keep にないものを撤回する（状態を expired にする）。
	Retract(ctx context.Context, householdID uuid.UUID, providerID string, taskID uuid.UUID, keep []string) error
	// RetractForPlant は、プロバイダの、植物への未回答の提案のうち、有効期間が validFrom に始まり、キーが keep にないものを撤回する。
	RetractForPlant(ctx context.Context, householdID uuid.UUID, providerID string, plantID uuid.UUID, validFrom civil.Date, keep []string) error
	// RetractProvider は、世帯の、プロバイダの未回答の提案をすべて撤回する。
	RetractProvider(ctx context.Context, householdID uuid.UUID, providerID string) error
	// ActivePlantIDs は、世帯の、アーカイブしていない植物の ID を返す。
	ActivePlantIDs(ctx context.Context, householdID uuid.UUID) ([]uuid.UUID, error)
	// HouseholdOf は、提案が属する世帯の ID を返す。提案がなければ domain.ErrNotFound を返す。
	HouseholdOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error)
	TimeZoneOf(ctx context.Context, householdID uuid.UUID) (string, error)
	// HemisphereOf は、世帯の半球を返す（冬の期間の最後の日を決めるため）。
	HemisphereOf(ctx context.Context, householdID uuid.UUID) (domain.Hemisphere, error)
	// ListActive は、on の日に有効な（未回答で、有効期間の中の）提案を、作った順に返す。
	ListActive(ctx context.Context, householdID uuid.UUID, on civil.Date) ([]domain.Suggestion, error)
	// Accept は、提案の行をロックして採用する（domain.PlanAcceptance）。タスクを作る提案なら、同じトランザクションでタスクを作る。
	// タスクを作らない提案では、ゼロ値のタスクを返す。
	Accept(ctx context.Context, householdID, id, actorID uuid.UUID, in domain.AcceptInput, today civil.Date) (domain.Suggestion, domain.CareTask, error)
	// Dismiss は、提案の行をロックして見送る（domain.CheckDismiss）。
	Dismiss(ctx context.Context, householdID, id, actorID uuid.UUID) (domain.Suggestion, error)
	// SaveGroup は、まとめた助言を、世帯にその日の1件として保存し、対象の植物を plantIDs に入れ替える（weather-advice 要件11-1・11-3）。
	// すでにあれば内容を新しくし、撤回していたら未回答に戻す。新しく作った・内容か対象が変わったときだけ changed を true にし、変更を知らせる。
	SaveGroup(ctx context.Context, s domain.Suggestion, plantIDs []uuid.UUID) (saved domain.Suggestion, changed bool, err error)
	// RetractGroups は、プロバイダの、validFrom に始まる未回答のまとめた助言のうち、キーが keep にないものを撤回する。
	RetractGroups(ctx context.Context, householdID uuid.UUID, providerID string, validFrom civil.Date, keep []string) error
	// Scope は、提案が属する世帯と、まとめの鍵（まとめない提案なら空）を返す。提案がなければ domain.ErrNotFound を返す。
	Scope(ctx context.Context, id uuid.UUID) (householdID uuid.UUID, groupKey string, err error)
	// Hide は、まとめた助言の行をロックし、いまの対象の植物を、メンバーに until の日まで示さないようにする（weather-advice 要件11-2）。
	// 提案の状態は変えない。未回答でなければ domain.CheckDismiss のエラーを返す。
	Hide(ctx context.Context, householdID, id, userID uuid.UUID, until civil.Date) (domain.Suggestion, error)
}

// AdviceEvaluator は、出来事をきっかけに提案を評価する（実装は SuggestionService）。
// 植物・タスク・置き場所のサービスが、変更のあとに呼ぶ。エラーを返さないので、元の操作の結果は変わらない。
type AdviceEvaluator interface {
	// Evaluate は、1つの植物を評価する。
	Evaluate(ctx context.Context, ev AdviceEvent) []domain.Suggestion
	// EvaluateHousehold は、世帯のすべての植物を評価し、まとめた助言を作り直す。
	EvaluateHousehold(ctx context.Context, householdID uuid.UUID, trigger advisor.Trigger)
}

// AdviceEvent は、提案を作るきっかけの出来事である。
type AdviceEvent struct {
	Trigger advisor.Trigger
	PlantID uuid.UUID
	TaskID  uuid.UUID // task_due_changed の対象のタスク
}

// SuggestionService は、助言プロバイダを呼んで提案を保存し、提案の一覧・採用・見送りを扱う（設計の判断3、要件19）。
// 表示・採用・見送りの流れはプロバイダの種類によらないので、新しいプロバイダは Registry に登録するだけで加えられる（要件19-5）。
type SuggestionService struct {
	repo     SuggestionRepository
	registry *advisor.Registry
	authz    *Authorizer
	now      func() time.Time
	logger   *slog.Logger
}

func NewSuggestionService(repo SuggestionRepository, registry *advisor.Registry, authz *Authorizer, now func() time.Time, logger *slog.Logger) *SuggestionService {
	return &SuggestionService{repo: repo, registry: registry, authz: authz, now: now, logger: logger}
}

// Evaluate は、きっかけのプロバイダを呼び、新しく保存した提案を返す。
// 植物の登録などの元の操作を失敗させないため、エラーは返さず記録だけする（設計の「プロバイダの障害」）。
// プロバイダのエラー・panic・形の誤った提案は、そのプロバイダ（その提案）だけを飛ばし、ほかのプロバイダは続ける。
// アーカイブした植物には、プロバイダを呼ばない。
//
// プロバイダが今回返さなかった前の未回答の提案は撤回する（範囲は retract）。予定日を変えたあとに前の予定日についての助言が、
// 予報が変わったあとに前の予報についての助言が残らないようにするため。失敗したプロバイダの提案は撤回しない。
//
// まとめた提案（GroupKey のある提案）は、ほかの植物があてはまるかわからないので、ここでは保存せず記録だけする（EvaluateHousehold で扱う）。
func (s *SuggestionService) Evaluate(ctx context.Context, ev AdviceEvent) []domain.Suggestion {
	return s.evaluatePlant(ctx, ev, nil)
}

// evaluatePlant は、1つの植物を評価する。groups があれば、まとめた提案を保存せずに groups に集める。
func (s *SuggestionService) evaluatePlant(ctx context.Context, ev AdviceEvent, groups *groupCollector) []domain.Suggestion {
	subject, err := s.repo.Subject(ctx, ev.PlantID)
	if err != nil {
		s.logger.ErrorContext(ctx, "load advice subject", "trigger", ev.Trigger, "plant_id", ev.PlantID, "error", err)
		if groups != nil && !errors.Is(err, domain.ErrNotFound) {
			// 読めなかった植物があてはまるかわからないので、まとめた助言は作り直さない（消えた植物は飛ばしてよい）
			for _, a := range s.registry.For(ev.Trigger) {
				groups.fail(a.ID())
			}
		}
		return nil
	}
	if subject.Plant.ArchivedAt != nil {
		return nil
	}
	in := advisor.Context{Trigger: ev.Trigger, Today: domain.TodayIn(s.now(), subject.Household.TimeZone), TaskID: ev.TaskID, Subject: subject}

	var created []domain.Suggestion
	for _, a := range s.registry.For(ev.Trigger) {
		proposals, err := advise(ctx, a, in)
		if err != nil {
			s.logger.ErrorContext(ctx, "advisor failed", "advisor", a.ID(), "trigger", ev.Trigger, "plant_id", ev.PlantID, "error", err)
			if groups != nil {
				groups.fail(a.ID())
			}
			continue
		}
		keep := make([]string, 0, len(proposals))
		for _, p := range proposals {
			if p.GroupKey != "" {
				s.collect(ctx, a.ID(), subject.Plant.ID, p, groups)
				continue
			}
			// 保存に失敗した提案も、プロバイダの今の考えには入っているので、撤回しない
			keep = append(keep, p.DedupeKey)
			saved, ok, err := s.save(ctx, a.ID(), subject, p)
			if err != nil {
				s.logger.ErrorContext(ctx, "save suggestion", "advisor", a.ID(), "dedupe_key", p.DedupeKey, "plant_id", ev.PlantID, "error", err)
				continue
			}
			if ok {
				created = append(created, saved)
			}
		}
		s.retract(ctx, a.ID(), in, keep)
	}
	return created
}

// collect は、まとめた提案を groups に集める。groups がなければ（1つの植物の評価なら）記録だけする。
func (s *SuggestionService) collect(ctx context.Context, providerID string, plantID uuid.UUID, p advisor.Proposal, groups *groupCollector) {
	if groups == nil {
		s.logger.ErrorContext(ctx, "grouped proposal outside household evaluation", "advisor", providerID, "group_key", p.GroupKey, "plant_id", plantID)
		return
	}
	if err := p.Validate(); err != nil {
		s.logger.ErrorContext(ctx, "invalid grouped proposal", "advisor", providerID, "group_key", p.GroupKey, "plant_id", plantID, "error", err)
		return
	}
	groups.add(providerID, plantID, p)
}

// EvaluateHousehold は、世帯の、アーカイブしていない植物を、きっかけで1つずつ評価する（weather-advice 要件7-8）。
// まとめた提案は、すべての植物を評価してから、プロバイダとまとめの鍵ごとに世帯に1件にして保存し、
// その日のほかのまとめた助言を撤回する（要件11-1・11-3）。植物の評価に失敗したプロバイダのまとめた助言は、
// 一部の植物だけでまとめると対象から漏れるので、保存も撤回もしない。
// きっかけのプロバイダがなければ、植物を読まない。エラーは返さず記録だけする。
func (s *SuggestionService) EvaluateHousehold(ctx context.Context, householdID uuid.UUID, trigger advisor.Trigger) {
	advisors := s.registry.For(trigger)
	if len(advisors) == 0 {
		return
	}
	plants, err := s.repo.ActivePlantIDs(ctx, householdID)
	if err != nil {
		s.logger.ErrorContext(ctx, "list household plants for advice", "trigger", trigger, "household_id", householdID, "error", err)
		return
	}
	groups := newGroupCollector()
	for _, id := range plants {
		s.evaluatePlant(ctx, AdviceEvent{Trigger: trigger, PlantID: id}, groups)
	}
	today, err := s.today(ctx, householdID)
	if err != nil {
		s.logger.ErrorContext(ctx, "household today for grouped advice", "trigger", trigger, "household_id", householdID, "error", err)
		return
	}
	for _, a := range advisors {
		if groups.failed[a.ID()] {
			continue
		}
		keep := []string{}
		for _, g := range groups.of(a.ID()) {
			sg, err := g.proposal.Suggestion(a.ID(), householdID, uuid.Nil)
			if err != nil {
				s.logger.ErrorContext(ctx, "build grouped suggestion", "advisor", a.ID(), "group_key", g.proposal.GroupKey, "error", err)
				continue
			}
			// 保存に失敗した助言も、プロバイダの今の考えには入っているので、撤回しない
			keep = append(keep, sg.DedupeKey)
			if _, _, err := s.repo.SaveGroup(ctx, sg, g.plants); err != nil {
				s.logger.ErrorContext(ctx, "save grouped suggestion", "advisor", a.ID(), "dedupe_key", sg.DedupeKey, "household_id", householdID, "error", err)
			}
		}
		if err := s.repo.RetractGroups(ctx, householdID, a.ID(), today, keep); err != nil {
			s.logger.ErrorContext(ctx, "retract grouped suggestions", "advisor", a.ID(), "household_id", householdID, "error", err)
		}
	}
}

// groupCollector は、世帯の評価で、プロバイダとまとめの鍵ごとに、まとめた提案とあてはまった植物を集める。
// 保存の順をそろえるため、鍵は初めて現れた順に持つ。
type groupCollector struct {
	groups map[string][]*collectedGroup // プロバイダの ID → まとめの鍵の順
	failed map[string]bool              // 植物の評価に失敗したプロバイダ
}

type collectedGroup struct {
	proposal advisor.Proposal // 最初にあてはまった植物の提案（理由の予報の値は世帯で同じ）
	plants   []uuid.UUID
}

func newGroupCollector() *groupCollector {
	return &groupCollector{groups: map[string][]*collectedGroup{}, failed: map[string]bool{}}
}

func (c *groupCollector) add(providerID string, plantID uuid.UUID, p advisor.Proposal) {
	for _, g := range c.groups[providerID] {
		if g.proposal.GroupKey == p.GroupKey {
			g.plants = append(g.plants, plantID)
			return
		}
	}
	c.groups[providerID] = append(c.groups[providerID], &collectedGroup{proposal: p, plants: []uuid.UUID{plantID}})
}

func (c *groupCollector) fail(providerID string)                 { c.failed[providerID] = true }
func (c *groupCollector) of(providerID string) []*collectedGroup { return c.groups[providerID] }

// RetractWeatherAdvice は、世帯の、天気の助言（weather_updated をきっかけに持つプロバイダの提案）の未回答のものを撤回する。
// 世帯の地点がなくなった・変わったときに使う（weather-advice 要件1-5）。エラーは返さず記録だけする。
func (s *SuggestionService) RetractWeatherAdvice(ctx context.Context, householdID uuid.UUID) {
	for _, a := range s.registry.For(advisor.TriggerWeatherUpdated) {
		if err := s.repo.RetractProvider(ctx, householdID, a.ID()); err != nil {
			s.logger.ErrorContext(ctx, "retract weather advice", "advisor", a.ID(), "household_id", householdID, "error", err)
		}
	}
}

// retract は、プロバイダが今回返さなかった前の提案を撤回する。撤回の範囲は、きっかけで決まる。
//   - タスクへの評価（TaskID がある）：そのタスクへの未回答の提案
//   - 日次・天気の更新・置き場所の変化：その植物への、今日に始まる未回答の提案（天気の助言は今日だけ有効なので、予報や置き場所が
//     変わって出さなくなった今日の助言を残さない。weather-advice の判断3・要件11-5）
func (s *SuggestionService) retract(ctx context.Context, providerID string, in advisor.Context, keep []string) {
	var err error
	switch {
	case in.TaskID != uuid.Nil:
		err = s.repo.Retract(ctx, in.Household.ID, providerID, in.TaskID, keep)
	case in.Trigger == advisor.TriggerDaily || in.Trigger == advisor.TriggerWeatherUpdated || in.Trigger == advisor.TriggerPlacementChanged:
		err = s.repo.RetractForPlant(ctx, in.Household.ID, providerID, in.Plant.ID, in.Today, keep)
	default:
		return
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "retract suggestions", "advisor", providerID, "trigger", in.Trigger, "plant_id", in.Plant.ID, "task_id", in.TaskID, "error", err)
	}
}

// advise は、プロバイダを呼ぶ。panic もエラーにして、元の操作を止めない。
func advise(ctx context.Context, a advisor.Advisor, in advisor.Context) (proposals []advisor.Proposal, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return a.Advise(ctx, in)
}

func (s *SuggestionService) save(ctx context.Context, providerID string, subject advisor.Subject, p advisor.Proposal) (domain.Suggestion, bool, error) {
	if err := p.Validate(); err != nil {
		return domain.Suggestion{}, false, fmt.Errorf("invalid proposal: %w", err)
	}
	sg, err := p.Suggestion(providerID, subject.Household.ID, subject.Plant.ID)
	if err != nil {
		return domain.Suggestion{}, false, err
	}
	return s.repo.Save(ctx, sg)
}

// List は、世帯の有効な提案を返す。閲覧者も見られる。日付を省くと、世帯のタイムゾーンでの今日にする（今日やること一覧と同じ）。
func (s *SuggestionService) List(ctx context.Context, userID, householdID uuid.UUID, date *string) ([]domain.Suggestion, error) {
	if _, err := s.authz.Require(ctx, userID, householdID, domain.ActionRead); err != nil {
		return nil, err
	}
	today, err := s.today(ctx, householdID)
	if err != nil {
		return nil, err
	}
	on, err := domain.TodayDate(date, today)
	if err != nil {
		return nil, err
	}
	return s.repo.ListActive(ctx, householdID, on)
}

// Accept は、提案を採用する。タスクを作る提案なら、提案日（日付を送れば、その日）を予定日にしたタスクを作る（要件17-4・17-5）。
// 編集者以上ができる（タスクを作るため）。対応した人と日時を記録する（要件19-6）。
func (s *SuggestionService) Accept(ctx context.Context, userID, suggestionID uuid.UUID, in domain.AcceptInput) (domain.Suggestion, domain.CareTask, error) {
	householdID, err := s.authorize(ctx, userID, suggestionID)
	if err != nil {
		return domain.Suggestion{}, domain.CareTask{}, err
	}
	today, err := s.today(ctx, householdID)
	if err != nil {
		return domain.Suggestion{}, domain.CareTask{}, err
	}
	sg, task, err := s.repo.Accept(ctx, householdID, suggestionID, userID, in, today)
	if err != nil {
		return domain.Suggestion{}, domain.CareTask{}, err
	}
	if task.ID != uuid.Nil {
		// 日付を変えて採用した日が、避ける時期のこともあるため（要件17-8）
		s.Evaluate(ctx, AdviceEvent{Trigger: advisor.TriggerTaskDueChanged, PlantID: sg.PlantID, TaskID: task.ID})
	}
	return sg, task, nil
}

// Dismiss は、提案を見送る。同じ重複防止のキーの提案は、このあと作らない（要件17-6）。編集者以上ができる。
// まとめた助言（weather-advice 要件11-2）は、世帯の状態を変えず、見送ったメンバーに、いまの対象の植物を今日まで示さない。
// 世帯の記録もほかのメンバーの画面も変えないので、閲覧者を含む世帯の全員ができる（要件11-4）。
// 冬の警告で in.MuteThisSeason なら、その冬の最後の日まで示さない（要件10-7）。ほかの提案で選ぶと入力の誤りにする。
func (s *SuggestionService) Dismiss(ctx context.Context, userID, suggestionID uuid.UUID, in domain.DismissInput) (domain.Suggestion, error) {
	householdID, groupKey, err := s.repo.Scope(ctx, suggestionID)
	if err != nil {
		return domain.Suggestion{}, err
	}
	// 「この冬は再表示しない」は冬の警告だけで選べる。権限の判定のあとで確かめる（権限のない人に提案の種類を明かさない）
	muteNotSupported := in.MuteThisSeason && !(domain.Suggestion{GroupKey: groupKey}).MutableForSeason()
	if groupKey == "" {
		if _, err := s.authz.Require(ctx, userID, householdID, domain.ActionTaskWrite); err != nil {
			return domain.Suggestion{}, err
		}
		if muteNotSupported {
			return domain.Suggestion{}, &domain.ValidationError{Fields: map[string]string{"muteThisSeason": "invalid"}}
		}
		return s.repo.Dismiss(ctx, householdID, suggestionID, userID)
	}
	if _, err := s.authz.Require(ctx, userID, householdID, domain.ActionRead); err != nil {
		return domain.Suggestion{}, err
	}
	if muteNotSupported {
		return domain.Suggestion{}, &domain.ValidationError{Fields: map[string]string{"muteThisSeason": "invalid"}}
	}
	until, err := s.today(ctx, householdID)
	if err != nil {
		return domain.Suggestion{}, err
	}
	if in.MuteThisSeason {
		// その冬の最後の日まで。冬の警告は冬の期間にだけ作るので、冬でないことはふつうないが、そのときは今日までにとどめる
		hemisphere, err := s.repo.HemisphereOf(ctx, householdID)
		if err != nil {
			return domain.Suggestion{}, err
		}
		if _, end, ok := domain.WinterSeason(until, hemisphere); ok {
			until = end
		}
	}
	return s.repo.Hide(ctx, householdID, suggestionID, userID, until)
}

// authorize は、提案の世帯で、タスクの権限を確かめる。入力の検証より先に行う。
func (s *SuggestionService) authorize(ctx context.Context, userID, suggestionID uuid.UUID) (uuid.UUID, error) {
	householdID, err := s.repo.HouseholdOf(ctx, suggestionID)
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := s.authz.Require(ctx, userID, householdID, domain.ActionTaskWrite); err != nil {
		return uuid.Nil, err
	}
	return householdID, nil
}

func (s *SuggestionService) today(ctx context.Context, householdID uuid.UUID) (civil.Date, error) {
	timeZone, err := s.repo.TimeZoneOf(ctx, householdID)
	if err != nil {
		return civil.Date{}, err
	}
	return domain.TodayIn(s.now(), timeZone), nil
}

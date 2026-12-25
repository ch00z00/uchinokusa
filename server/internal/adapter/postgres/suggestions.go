package postgres

import (
	"context"
	"errors"
	"fmt"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ch00z00/uchinokusa/server/internal/adapter/postgres/sqlcgen"
	"github.com/ch00z00/uchinokusa/server/internal/advisor"
	"github.com/ch00z00/uchinokusa/server/internal/domain"
)

// RecentRecordLimit は、プロバイダに渡す最近の記録の件数である。
const RecentRecordLimit = 30

// SuggestionRepository は、app.SuggestionRepository の PostgreSQL の実装である。
type SuggestionRepository struct {
	pool *pgxpool.Pool
	q    *sqlcgen.Queries
}

func NewSuggestionRepository(pool *pgxpool.Pool) *SuggestionRepository {
	return &SuggestionRepository{pool: pool, q: sqlcgen.New(pool)}
}

// Subject は、植物と、その世帯・植物マスタ・置き場所・タスク（削除を除く）・最近の記録・世帯の地点の予報を返す。植物がなければ domain.ErrNotFound を返す。
func (r *SuggestionRepository) Subject(ctx context.Context, plantID uuid.UUID) (advisor.Subject, error) {
	householdID, err := r.q.GetPlantHouseholdID(ctx, plantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return advisor.Subject{}, domain.ErrNotFound
	}
	if err != nil {
		return advisor.Subject{}, fmt.Errorf("get plant household: %w", err)
	}
	plant, err := r.q.GetPlant(ctx, sqlcgen.GetPlantParams{ID: plantID, HouseholdID: householdID})
	if err != nil {
		return advisor.Subject{}, fmt.Errorf("get plant: %w", err)
	}
	household, err := r.q.GetHousehold(ctx, householdID)
	if err != nil {
		return advisor.Subject{}, fmt.Errorf("get household: %w", err)
	}
	sub := advisor.Subject{Household: toDomainHousehold(household), Plant: toDomainPlant(plant)}

	if plant.Plant.SpeciesID.Valid {
		row, err := r.q.GetAdviceSpecies(ctx, plant.Plant.SpeciesID.UUID)
		if err != nil {
			return advisor.Subject{}, fmt.Errorf("get species: %w", err)
		}
		species, err := toDomainSpecies(row)
		if err != nil {
			return advisor.Subject{}, err
		}
		sub.Species = &species
	}
	if plant.Plant.LocationID.Valid {
		row, err := r.q.GetAdviceLocation(ctx, sqlcgen.GetAdviceLocationParams{ID: plant.Plant.LocationID.UUID, HouseholdID: householdID})
		if err != nil {
			return advisor.Subject{}, fmt.Errorf("get location: %w", err)
		}
		location := toDomainLocation(row, 0)
		sub.Location = &location
	}

	tasks, err := r.q.ListCareTasks(ctx, sqlcgen.ListCareTasksParams{HouseholdID: householdID, PlantID: plantID})
	if err != nil {
		return advisor.Subject{}, fmt.Errorf("list care tasks: %w", err)
	}
	for _, row := range tasks {
		t, err := toDomainCareTask(row)
		if err != nil {
			return advisor.Subject{}, err
		}
		sub.Tasks = append(sub.Tasks, t)
	}
	if p := sub.Household.WeatherPoint; p != nil {
		days, err := r.q.ListForecastDays(ctx, sqlcgen.ListForecastDaysParams{Lat: p.Lat, Lon: p.Lon})
		if err != nil {
			return advisor.Subject{}, fmt.Errorf("list forecast days: %w", err)
		}
		if len(days) > 0 {
			forecast := toDomainForecast(*p, days)
			sub.Forecast = &forecast
		}
	}
	records, err := r.q.ListPlantRecords(ctx, sqlcgen.ListPlantRecordsParams{HouseholdID: householdID, PlantID: plantID, RowLimit: RecentRecordLimit})
	if err != nil {
		return advisor.Subject{}, fmt.Errorf("list plant records: %w", err)
	}
	for _, row := range records {
		sub.Records = append(sub.Records, toDomainCareRecord(row))
	}
	return sub, nil
}

// Save は、提案を保存する。世帯に同じ重複防止のキーの提案があれば、保存せず created を false にする。
// 撤回した（expired の）提案なら、新しい内容で未回答に戻し、created を true にする。
func (r *SuggestionRepository) Save(ctx context.Context, s domain.Suggestion) (domain.Suggestion, bool, error) {
	seasonal, err := marshalSeasonal(s.TaskSchedule.Seasonal)
	if err != nil {
		return domain.Suggestion{}, false, err
	}
	params := sqlcgen.CreateSuggestionParams{
		HouseholdID:           s.HouseholdID,
		PlantID:               nullUUID(s.PlantID),
		TaskID:                nullUUID(s.TaskID),
		ProviderID:            s.ProviderID,
		Kind:                  string(s.Kind),
		Action:                string(s.Action),
		TaskKind:              nullIfEmpty(string(s.TaskKind)),
		TaskSeasonalIntervals: seasonal,
		ProposedDate:          pgDate(s.ProposedDate),
		ConditionText:         nullIfEmpty(s.ConditionText),
		MessageKey:            s.MessageKey,
		MessageParams:         s.MessageParams,
		ReasonKey:             s.ReasonKey,
		ReasonParams:          s.ReasonParams,
		ValidFrom:             pgDate(s.ValidFrom),
		ValidUntil:            pgDate(s.ValidUntil),
		DedupeKey:             s.DedupeKey,
	}
	if base := s.TaskSchedule.Base; base.Value > 0 {
		params.TaskIntervalValue = pgtype.Int4{Int32: int32(base.Value), Valid: true}
		params.TaskIntervalUnit = nullIfEmpty(string(base.Unit))
	}
	var (
		saved   domain.Suggestion
		created bool
	)
	err = withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		row, err := q.CreateSuggestion(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // 同じキーの、撤回していない提案がある。変更はないので、イベントも出さない
		}
		if err != nil {
			return fmt.Errorf("create suggestion: %w", err)
		}
		if saved, err = toDomainSuggestion(row); err != nil {
			return err
		}
		created = true
		// 撤回した提案を未回答に戻した場合も、アプリには新しく現れた提案なので created にする
		ch.add(saved.HouseholdID, domain.ChangeSuggestion, saved.ID, domain.ChangeCreated, saved.PlantID)
		return nil
	})
	return saved, created, err
}

// Retract は、プロバイダの、タスクへの未回答の提案のうち、キーが keep にないものを撤回する（状態を expired にする）。
func (r *SuggestionRepository) Retract(ctx context.Context, householdID uuid.UUID, providerID string, taskID uuid.UUID, keep []string) error {
	if keep == nil {
		keep = []string{} // NULL の配列では <> ALL が NULL になり、何も撤回しないため
	}
	return withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		rows, err := q.RetractSuggestions(ctx, sqlcgen.RetractSuggestionsParams{HouseholdID: householdID, ProviderID: providerID, TaskID: nullUUID(taskID), KeepKeys: keep})
		if err != nil {
			return fmt.Errorf("retract suggestions: %w", err)
		}
		for _, row := range rows {
			ch.add(householdID, domain.ChangeSuggestion, row.ID, domain.ChangeUpdated, row.PlantID.UUID)
		}
		return nil
	})
}

// RetractForPlant は、プロバイダの、植物への未回答の提案のうち、有効期間が validFrom に始まり、キーが keep にないものを撤回する。
func (r *SuggestionRepository) RetractForPlant(ctx context.Context, householdID uuid.UUID, providerID string, plantID uuid.UUID, validFrom civil.Date, keep []string) error {
	if keep == nil {
		keep = []string{} // NULL の配列では <> ALL が NULL になり、何も撤回しないため
	}
	return withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		rows, err := q.RetractPlantSuggestions(ctx, sqlcgen.RetractPlantSuggestionsParams{
			HouseholdID: householdID, ProviderID: providerID, PlantID: nullUUID(plantID), ValidFrom: pgDate(validFrom), KeepKeys: keep,
		})
		if err != nil {
			return fmt.Errorf("retract plant suggestions: %w", err)
		}
		for _, row := range rows {
			ch.add(householdID, domain.ChangeSuggestion, row.ID, domain.ChangeUpdated, row.PlantID.UUID)
		}
		return nil
	})
}

// RetractProvider は、世帯の、プロバイダの未回答の提案をすべて撤回する。
func (r *SuggestionRepository) RetractProvider(ctx context.Context, householdID uuid.UUID, providerID string) error {
	return withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		rows, err := q.RetractProviderSuggestions(ctx, sqlcgen.RetractProviderSuggestionsParams{HouseholdID: householdID, ProviderID: providerID})
		if err != nil {
			return fmt.Errorf("retract provider suggestions: %w", err)
		}
		for _, row := range rows {
			ch.add(householdID, domain.ChangeSuggestion, row.ID, domain.ChangeUpdated, row.PlantID.UUID)
		}
		return nil
	})
}

// ActivePlantIDs は、世帯の、アーカイブしていない植物の ID を返す。
func (r *SuggestionRepository) ActivePlantIDs(ctx context.Context, householdID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q.ListHouseholdActivePlantIDs(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("list household active plants: %w", err)
	}
	return ids, nil
}

// HouseholdOf は、提案が属する世帯の ID を返す。提案がなければ domain.ErrNotFound を返す。
func (r *SuggestionRepository) HouseholdOf(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	householdID, err := r.q.GetSuggestionHouseholdID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, domain.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("get suggestion household: %w", err)
	}
	return householdID, nil
}

// HemisphereOf は、世帯の半球を返す。世帯がなければ domain.ErrNotFound を返す。
func (r *SuggestionRepository) HemisphereOf(ctx context.Context, householdID uuid.UUID) (domain.Hemisphere, error) {
	h, err := r.q.GetHousehold(ctx, householdID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get household: %w", err)
	}
	return toDomainHousehold(h).Hemisphere, nil
}

// TimeZoneOf は、世帯のタイムゾーンを返す。
func (r *SuggestionRepository) TimeZoneOf(ctx context.Context, householdID uuid.UUID) (string, error) {
	tz, err := r.q.GetHouseholdTimeZone(ctx, householdID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get household time zone: %w", err)
	}
	return tz, nil
}

// ListActive は、on の日に有効な提案を、作った順に返す。
func (r *SuggestionRepository) ListActive(ctx context.Context, householdID uuid.UUID, on civil.Date) ([]domain.Suggestion, error) {
	rows, err := r.q.ListActiveSuggestions(ctx, sqlcgen.ListActiveSuggestionsParams{HouseholdID: householdID, OnDate: pgDate(on)})
	if err != nil {
		return nil, fmt.Errorf("list active suggestions: %w", err)
	}
	return toDomainSuggestions(rows)
}

// Accept は、提案の行をロックして採用する。タスクを作る提案なら、同じトランザクションでタスクを作る。
// 同時の採用は行ロックで順番に処理され、後のほうは採用済みの提案を見て already_responded になる。
func (r *SuggestionRepository) Accept(ctx context.Context, householdID, id, actorID uuid.UUID, in domain.AcceptInput, today civil.Date) (domain.Suggestion, domain.CareTask, error) {
	var (
		suggestion domain.Suggestion
		task       domain.CareTask
	)
	err := r.respond(ctx, householdID, id, actorID, domain.SuggestionAccepted, func(q *sqlcgen.Queries, ch *changes, s domain.Suggestion) error {
		plan, err := domain.PlanAcceptance(s, in, today)
		if err != nil {
			return err
		}
		if plan.Task != nil {
			if task, err = createCareTask(ctx, q, ch, householdID, s.PlantID, *plan.Task); err != nil {
				return err
			}
		}
		return nil
	}, &suggestion)
	return suggestion, task, err
}

// Dismiss は、提案の行をロックして見送る。
func (r *SuggestionRepository) Dismiss(ctx context.Context, householdID, id, actorID uuid.UUID) (domain.Suggestion, error) {
	var suggestion domain.Suggestion
	err := r.respond(ctx, householdID, id, actorID, domain.SuggestionDismissed, func(_ *sqlcgen.Queries, _ *changes, s domain.Suggestion) error {
		return domain.CheckDismiss(s)
	}, &suggestion)
	return suggestion, err
}

// respond は、提案の行をロックし、apply（規則の確認と、採用で作るタスク）のあとに、対応を記録する。
func (r *SuggestionRepository) respond(ctx context.Context, householdID, id, actorID uuid.UUID, status domain.SuggestionStatus,
	apply func(*sqlcgen.Queries, *changes, domain.Suggestion) error, out *domain.Suggestion) error {
	return withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		row, err := q.LockSuggestion(ctx, sqlcgen.LockSuggestionParams{ID: id, HouseholdID: householdID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock suggestion: %w", err)
		}
		current, err := toDomainSuggestion(row)
		if err != nil {
			return err
		}
		if err := apply(q, ch, current); err != nil {
			return err
		}
		ch.add(householdID, domain.ChangeSuggestion, id, domain.ChangeUpdated, current.PlantID)
		updated, err := q.RespondSuggestion(ctx, sqlcgen.RespondSuggestionParams{ID: id, Status: string(status), RespondedBy: nullUUID(actorID)})
		if err != nil {
			return fmt.Errorf("respond suggestion: %w", err)
		}
		*out, err = toDomainSuggestion(updated)
		return err
	})
}

// SaveGroup は、まとめた助言を、世帯にその日の1件として保存し、対象の植物を plantIDs に入れ替える（weather-advice 要件11-1・11-3）。
// その日の1件がなければ作り、あれば行をロックして、内容を新しくする（撤回していたら未回答に戻す）。
// 作った・内容か対象が変わったときだけ changed を true にし、変更を知らせる（何も変わらない作り直しで、アプリに取り直させないため）。
func (r *SuggestionRepository) SaveGroup(ctx context.Context, s domain.Suggestion, plantIDs []uuid.UUID) (domain.Suggestion, bool, error) {
	if plantIDs == nil {
		plantIDs = []uuid.UUID{} // NULL の配列では <> ALL が NULL になり、何も外さないため
	}
	var (
		saved   domain.Suggestion
		changed bool
	)
	err := withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		op := domain.ChangeUpdated
		row, err := q.InsertGroupSuggestion(ctx, sqlcgen.InsertGroupSuggestionParams{
			HouseholdID: s.HouseholdID, ProviderID: s.ProviderID, Kind: string(s.Kind), Action: string(s.Action),
			MessageKey: s.MessageKey, MessageParams: s.MessageParams, ReasonKey: s.ReasonKey, ReasonParams: s.ReasonParams,
			ValidFrom: pgDate(s.ValidFrom), ValidUntil: pgDate(s.ValidUntil), DedupeKey: s.DedupeKey, GroupKey: &s.GroupKey,
		})
		switch {
		case err == nil:
			changed, op = true, domain.ChangeCreated
		case errors.Is(err, pgx.ErrNoRows):
			// その日の1件がある。ロックして、内容が変わったときだけ書き換える
			if row, err = q.LockGroupSuggestion(ctx, sqlcgen.LockGroupSuggestionParams{HouseholdID: s.HouseholdID, DedupeKey: s.DedupeKey}); err != nil {
				return fmt.Errorf("lock group suggestion: %w", err)
			}
			refreshed, err := q.RefreshGroupSuggestion(ctx, sqlcgen.RefreshGroupSuggestionParams{
				ID: row.ID, Kind: string(s.Kind), MessageKey: s.MessageKey, MessageParams: s.MessageParams, ReasonKey: s.ReasonKey, ReasonParams: s.ReasonParams,
			})
			switch {
			case err == nil:
				row, changed = refreshed, true
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("refresh group suggestion: %w", err)
			}
		default:
			return fmt.Errorf("insert group suggestion: %w", err)
		}

		removed, err := q.RemoveGroupTargets(ctx, sqlcgen.RemoveGroupTargetsParams{SuggestionID: row.ID, PlantIds: plantIDs})
		if err != nil {
			return fmt.Errorf("remove group targets: %w", err)
		}
		added, err := q.AddGroupTargets(ctx, sqlcgen.AddGroupTargetsParams{SuggestionID: row.ID, PlantIds: plantIDs, HouseholdID: s.HouseholdID})
		if err != nil {
			return fmt.Errorf("add group targets: %w", err)
		}
		changed = changed || len(removed) > 0 || len(added) > 0
		if saved, err = toDomainSuggestion(row); err != nil {
			return err
		}
		if changed {
			ch.add(s.HouseholdID, domain.ChangeSuggestion, saved.ID, op, uuid.Nil) // まとめた助言は植物を持たない
		}
		return nil
	})
	return saved, changed, err
}

// RetractGroups は、プロバイダの、validFrom に始まる未回答のまとめた助言のうち、キーが keep にないものを撤回する。
func (r *SuggestionRepository) RetractGroups(ctx context.Context, householdID uuid.UUID, providerID string, validFrom civil.Date, keep []string) error {
	if keep == nil {
		keep = []string{} // NULL の配列では <> ALL が NULL になり、何も撤回しないため
	}
	return withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		ids, err := q.RetractGroupSuggestions(ctx, sqlcgen.RetractGroupSuggestionsParams{
			HouseholdID: householdID, ProviderID: providerID, ValidFrom: pgDate(validFrom), KeepKeys: keep,
		})
		if err != nil {
			return fmt.Errorf("retract group suggestions: %w", err)
		}
		for _, id := range ids {
			ch.add(householdID, domain.ChangeSuggestion, id, domain.ChangeUpdated, uuid.Nil)
		}
		return nil
	})
}

// Scope は、提案が属する世帯と、まとめの鍵（まとめない提案なら空）を返す。提案がなければ domain.ErrNotFound を返す。
func (r *SuggestionRepository) Scope(ctx context.Context, id uuid.UUID) (uuid.UUID, string, error) {
	row, err := r.q.GetSuggestionScope(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", domain.ErrNotFound
	}
	if err != nil {
		return uuid.Nil, "", fmt.Errorf("get suggestion scope: %w", err)
	}
	return row.HouseholdID, emptyIfNull(row.GroupKey), nil
}

// Hide は、まとめた助言の行をロックし、いまの対象の植物を、メンバーに until の日まで示さないようにする（weather-advice 要件11-2）。
// 提案の状態は変えないので、ほかのメンバーには出続ける。見送ったメンバーのほかの端末の表示をそろえるため、変更は知らせる。
func (r *SuggestionRepository) Hide(ctx context.Context, householdID, id, userID uuid.UUID, until civil.Date) (domain.Suggestion, error) {
	var out domain.Suggestion
	err := withChanges(ctx, r.pool, func(q *sqlcgen.Queries, ch *changes) error {
		row, err := q.LockSuggestion(ctx, sqlcgen.LockSuggestionParams{ID: id, HouseholdID: householdID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock suggestion: %w", err)
		}
		if out, err = toDomainSuggestion(row); err != nil {
			return err
		}
		if err := domain.CheckDismiss(out); err != nil {
			return err
		}
		if err := q.HideGroupTargets(ctx, sqlcgen.HideGroupTargetsParams{
			UserID: userID, GroupKey: out.GroupKey, HiddenUntil: pgDate(until), SuggestionID: id,
		}); err != nil {
			return fmt.Errorf("hide group targets: %w", err)
		}
		ch.add(householdID, domain.ChangeSuggestion, id, domain.ChangeUpdated, uuid.Nil)
		return nil
	})
	return out, err
}

func toDomainSuggestions(rows []sqlcgen.Suggestion) ([]domain.Suggestion, error) {
	out := make([]domain.Suggestion, 0, len(rows))
	for _, row := range rows {
		s, err := toDomainSuggestion(row)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func toDomainSuggestion(row sqlcgen.Suggestion) (domain.Suggestion, error) {
	seasonal, err := unmarshalSeasonal(row.TaskSeasonalIntervals)
	if err != nil {
		return domain.Suggestion{}, fmt.Errorf("suggestion %s: unmarshal seasonal intervals: %w", row.ID, err)
	}
	s := domain.Suggestion{
		ID:            row.ID,
		HouseholdID:   row.HouseholdID,
		PlantID:       row.PlantID.UUID,
		TaskID:        row.TaskID.UUID,
		ProviderID:    row.ProviderID,
		Kind:          domain.SuggestionKind(row.Kind),
		Action:        domain.SuggestionAction(row.Action),
		TaskKind:      domain.CareKind(emptyIfNull(row.TaskKind)),
		TaskSchedule:  domain.Schedule{Seasonal: seasonal},
		ProposedDate:  civilDate(row.ProposedDate),
		ConditionText: emptyIfNull(row.ConditionText),
		MessageKey:    row.MessageKey,
		MessageParams: row.MessageParams,
		ReasonKey:     row.ReasonKey,
		ReasonParams:  row.ReasonParams,
		ValidFrom:     civilDate(row.ValidFrom),
		ValidUntil:    civilDate(row.ValidUntil),
		DedupeKey:     row.DedupeKey,
		GroupKey:      emptyIfNull(row.GroupKey),
		Status:        domain.SuggestionStatus(row.Status),
		RespondedBy:   row.RespondedBy,
		CreatedAt:     row.CreatedAt,
	}
	if row.TaskIntervalValue.Valid {
		s.TaskSchedule.Base = domain.Interval{Value: int(row.TaskIntervalValue.Int32), Unit: domain.IntervalUnit(emptyIfNull(row.TaskIntervalUnit))}
	}
	if row.RespondedAt != nil {
		s.RespondedAt = *row.RespondedAt
	}
	return s, nil
}

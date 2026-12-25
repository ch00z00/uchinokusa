package job

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ch00z00/uchinokusa/server/internal/advisor"
)

// HouseholdLister は、助言の対象の世帯を返す（実装は postgres.PlantRepository）。
type HouseholdLister interface {
	// AdviceHouseholdIDs は、アーカイブしていない植物のある世帯の ID を返す。
	AdviceHouseholdIDs(ctx context.Context) ([]uuid.UUID, error)
}

// HouseholdEvaluator は、世帯の植物を、きっかけで評価する（実装は app.SuggestionService）。
// エラーを返さない（プロバイダの失敗はログに残し、ほかの植物・世帯の評価を続ける）。
type HouseholdEvaluator interface {
	EvaluateHousehold(ctx context.Context, householdID uuid.UUID, trigger advisor.Trigger)
}

// DailyAdvice は、毎日の評価をきっかけ（advisor.TriggerDaily）とする助言プロバイダを、世帯ごとに呼ぶジョブである（要件19-5）。
// フェーズ2から、天気の助言のプロバイダ（advisor.Weather）が対象になる。予報の取得のジョブの朝の回のあとに動かす。
// 屋外の助言を、規則ごとに世帯に1件にまとめるので（weather-advice 要件11-1）、植物ごとではなく世帯ごとに評価する。
type DailyAdvice struct {
	registry   *advisor.Registry
	households HouseholdLister
	advice     HouseholdEvaluator
}

func NewDailyAdvice(registry *advisor.Registry, households HouseholdLister, advice HouseholdEvaluator) *DailyAdvice {
	return &DailyAdvice{registry: registry, households: households, advice: advice}
}

func (d *DailyAdvice) Name() string { return "daily-advice" }

// Run は、世帯ごとに、毎日のきっかけで評価する。提案の保存・重複の防止は SuggestionService が行うので、
// 同じ日に二重に実行しても、同じ提案は増えない（docs/decisions/0027）。処理件数は、評価した世帯の数である。
func (d *DailyAdvice) Run(ctx context.Context) (Result, error) {
	var res Result
	if len(d.registry.For(advisor.TriggerDaily)) == 0 {
		return res, nil // 呼ぶプロバイダがなければ、世帯を読むだけ無駄になる
	}
	ids, err := d.households.AdviceHouseholdIDs(ctx)
	if err != nil {
		return res, fmt.Errorf("list advice households: %w", err)
	}
	for _, id := range ids {
		d.advice.EvaluateHousehold(ctx, id, advisor.TriggerDaily)
		res.Processed++
	}
	return res, nil
}

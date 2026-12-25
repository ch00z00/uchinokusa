import type { components } from '@/api/schema';

export type SkipReason = components['schemas']['SkipReason'];
export const skipReasons: readonly SkipReason[] = ['soil_wet', 'bad_weather', 'plant_weak', 'other'];

/**
 * スキップの入力（TODAY-03、要件10-6〜10-8）。
 * 「その他」の自由入力（API の `reasonText`）は聞かない。書く手間のわりに、使い道が履歴の表示だけのため（2026-12-25 にユーザーが決定）
 */
export type SkipForm = {
  /** 空なら理由なし（任意） */
  reason: SkipReason | '';
  /** 次回の確認日（`YYYY-MM-DD`）。初期値は明日 */
  recheckOn: string;
};

export type SkipField = 'recheckOn';
export type SkipFieldError = 'past';

export const emptySkipForm = (tomorrow: string): SkipForm => ({ reason: '', recheckOn: tomorrow });

/** 入力の誤り。確認日は明日以降（サーバーと同じ決まり） */
export function validateSkip(form: SkipForm, tomorrow: string): Partial<Record<SkipField, SkipFieldError>> {
  const errors: Partial<Record<SkipField, SkipFieldError>> = {};
  // YYYY-MM-DD は文字列の順が日付の順
  if (form.recheckOn < tomorrow) errors.recheckOn = 'past';
  return errors;
}

/** 送る値。理由がなければ送らない */
export function toSkipRequest(form: SkipForm, cycleSeq: number): components['schemas']['SkipCareTaskRequest'] {
  return {
    cycleSeq,
    ...(form.reason !== '' ? { reason: form.reason } : {}),
    recheckOn: form.recheckOn,
  };
}

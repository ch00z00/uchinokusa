import type { TFunction } from 'i18next';

import { normalizeRole } from '@/features/household/permissions';
import type { Suggestion } from '@/features/suggestion/suggestionText';
import type { SkipReason } from '@/features/today/skip';
import type { TodayItem } from '@/features/today/todayList';

/**
 * 天気の助言（weather-advice）。サーバーは文言ではなく、規則のキーと予報の値を返す（要件9-6・8-4）：
 * `messageKey` は `weather.<規則のID>`、`reasonKey` は `weather.<規則のID>.reason`、
 * `reasonParams` に予報の値としきい値（名前は HANDOFF-mobile.md の「バックエンドへの依頼」の 7）。
 * アプリは `weather.advice.<規則のID>.message`・`.reason` の文言を引く。知らない規則・値が欠けた理由は、一般的な文にする
 */
const weatherProvider = /^weather\./;

export function isWeatherSuggestion(suggestion: Suggestion): boolean {
  return weatherProvider.test(suggestion.providerId);
}

/** 規則の ID（`weather.heat_outdoor` → `heat_outdoor`）。形が違えば undefined */
function ruleId(suggestion: Suggestion): string | undefined {
  return /^weather\.(\w+)$/.exec(suggestion.messageKey)?.[1];
}

/** 予報の値は、小数1桁までにする（36.43 → 36.4、35 → 35） */
function formatParams(params: Record<string, unknown>): Record<string, unknown> {
  return Object.fromEntries(
    Object.entries(params).map(([key, value]) => [
      key,
      typeof value === 'number' ? String(Math.round(value * 10) / 10) : value,
    ]),
  );
}

/** 文言の中の {{名前}} が、すべて値にあるか（欠けていれば、その文言を使わない） */
function hasAllParams(template: string, params: Record<string, unknown>): boolean {
  return [...template.matchAll(/\{\{(\w+)\}\}/g)].every(
    ([, name]) => params[name] !== undefined && params[name] !== null,
  );
}

/** 文言を引く。キーがない・値が欠けているなら undefined */
function lookup(key: string, params: Record<string, unknown>, t: TFunction): string | undefined {
  // キーはサーバーの規則から作るので、型のあるキーではなく、既定値つきで引く（キーがなければ空）
  const template = t(key, { defaultValue: '', skipInterpolation: true });
  if (typeof template !== 'string' || template === '' || !hasAllParams(template, params)) return undefined;
  return t(key, { ...params, defaultValue: '' });
}

/** 天気の助言の本文と理由。`plantName` は、タスクに結びつかない助言（plantAdvice）の対象の植物 */
export function weatherAdviceText(
  suggestion: Suggestion,
  t: TFunction,
  plantName?: string,
): { message: string; reason: string; known: boolean } {
  const rule = ruleId(suggestion);
  const messageParams = { ...formatParams(suggestion.messageParams), plant: plantName ?? '' };
  const message = rule ? lookup(`weather.advice.${rule}.message`, messageParams, t) : undefined;
  const reason = rule ? lookup(`weather.advice.${rule}.reason`, formatParams(suggestion.reasonParams), t) : undefined;
  return {
    message: message ?? t('weather.advice.general.message', { plant: plantName ?? '' }),
    reason: reason ?? t('weather.advice.general.reason'),
    known: message !== undefined,
  };
}

/** スキップの理由の初期値。天気の「今日は不要」の助言があるタスクなら「天気が悪い」（要件7-5） */
export function skipReasonFor(item: TodayItem): SkipReason | '' {
  return item.suggestions.some((s) => s.kind === 'avoid' && isWeatherSuggestion(s)) ? 'bad_weather' : '';
}

/**
 * 地域が足りず天気を使えないことの案内を出すか（要件1-8）。地域を直せるのはオーナーだけなので、オーナーにだけ出す。
 * `pending`（準備中）は、待てば使えるようになるので出さない
 */
export function showsWeatherHint(status: string | undefined, role: string): boolean {
  return (status === 'region_incomplete' || status === 'place_not_found') && normalizeRole(role) === 'owner';
}

import type { TFunction } from 'i18next';

const known = ['active', 'pending', 'place_not_found', 'region_incomplete'] as const;
type KnownStatus = (typeof known)[number];

/**
 * 世帯の地域の行に添える、天気の状態の文（HH-01。weather-advice 要件1-8、1-9）。
 * 知らない状態（今後も追加されうる）と、状態がないときは undefined（何も出さない）
 */
export function weatherStatusText(status: string | undefined, t: TFunction): string | undefined {
  if (!known.includes(status as KnownStatus)) return undefined;
  return t(`weather.status.${status as KnownStatus}`);
}

import { router } from 'expo-router';

// 植物の登録・編集の「＋ 新しい置き場所」から、置き場所の追加（LOC-02）を開き、作った置き場所を植物の欄に返す。
// 設定の置き場所の一覧から開くときは、返す先がない
let onCreated: ((locationId: string) => void) | null = null;

/** 置き場所の追加を開く。replace なら、今の画面（選択肢のシート）を置き換える */
export function openNewLocation(
  options: { onCreated?: (locationId: string) => void; replace?: boolean; householdId?: string } = {},
): void {
  onCreated = options.onCreated ?? null;
  // 設定から開くときは、管理している世帯を渡す（表示中の世帯とは限らない。19.4）
  const href = {
    pathname: '/locations/new' as const,
    params: options.householdId ? { householdId: options.householdId } : {},
  };
  if (options.replace) router.replace(href);
  else router.push(href);
}

/** 作った置き場所を、開いた欄に返す */
export function notifyLocationCreated(locationId: string): void {
  onCreated?.(locationId);
  onCreated = null;
}

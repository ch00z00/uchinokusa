import type { QueryClient } from '@tanstack/react-query';

import { householdKeys } from '@/features/household/householdKeys';

import { checkVersion, invalidationTargets, type ChangedMessage } from './messages';

/** 世帯のデータすべて（世帯の取得と、植物の詳細）を取り直す。植物の詳細は世帯ごとに分けられないので、すべて */
const refreshHousehold = (queryClient: QueryClient, householdId: string) =>
  Promise.all([
    queryClient.invalidateQueries({ queryKey: ['households', householdId] }),
    queryClient.invalidateQueries({ queryKey: ['plants'] }),
    queryClient.invalidateQueries({ queryKey: householdKeys.all, exact: true }),
  ]);

/**
 * WebSocket で受け取ったことを、TanStack Query のキャッシュに反映する（要件11-1・11-5・4-6・4-7）。
 * 世帯ごとに、最後に受け取った変更の番号を覚えておき、古いイベントを捨て、取りこぼしに気づく。
 * 接続やトーストからは切り離してあり、テストでは本物の QueryClient で確かめる
 */
export function createCacheSync(queryClient: QueryClient) {
  // 世帯ごとに、最後に受け取ったバージョン番号
  const versions = new Map<string, number>();

  return {
    /** 購読できたら、その世帯のデータを取り直す（切れていたあいだの変更を取り込む。要件11-5） */
    subscribed(householdIds: string[]): Promise<unknown> {
      return Promise.all(
        householdIds.map((id) => {
          versions.delete(id);
          return refreshHousehold(queryClient, id);
        }),
      );
    },

    /**
     * 変更イベントに応じて、該当するデータを取り直す。取り込んだら、取り直しが終わる Promise を返す。
     * もう取り込んだ番号（同じ・古い）なら、何もせずに null を返す
     */
    changed(event: ChangedMessage): Promise<unknown> | null {
      const result = checkVersion(versions.get(event.householdId), event.version);
      if (result === 'stale') return null;
      versions.set(event.householdId, event.version);
      // 番号が飛んだら取りこぼしがあるので、世帯のデータをすべて取り直す
      return result === 'gap'
        ? refreshHousehold(queryClient, event.householdId)
        : Promise.all(invalidationTargets(event).map((target) => queryClient.invalidateQueries(target)));
    },

    /** 世帯から外されたら、その世帯のデータを消し、世帯の一覧を取り直す（要件4-7） */
    revoked(householdId: string): Promise<unknown> {
      versions.delete(householdId);
      queryClient.removeQueries({ queryKey: ['households', householdId] });
      return queryClient.invalidateQueries({ queryKey: householdKeys.all, exact: true });
    },

    /** ロールは世帯の一覧から出しているので、取り直すと操作の出し分けが変わる（要件4-6） */
    roleChanged(householdId: string): Promise<unknown> {
      return Promise.all([
        queryClient.invalidateQueries({ queryKey: householdKeys.all, exact: true }),
        queryClient.invalidateQueries({ queryKey: householdKeys.members(householdId) }),
      ]);
    },
  };
}

export type CacheSync = ReturnType<typeof createCacheSync>;

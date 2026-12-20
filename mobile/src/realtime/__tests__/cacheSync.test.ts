import { QueryClient, type QueryKey } from '@tanstack/react-query';

import { createCacheSync } from '../cacheSync';
import type { ChangedMessage } from '../messages';

// 変更イベントを受けたときに、キャッシュのどのデータを取り直すか（要件11-1・11-5・4-6・4-7）。
// 本物の QueryClient に世帯や植物のデータを入れておき、イベントのあとで、取り直しの対象（無効）になったものを見る

const keys = {
  households: ['households'],
  today1: ['households', 'h1', 'today', '2026-12-08'],
  plantList1: ['households', 'h1', 'plants'],
  members1: ['households', 'h1', 'members'],
  today2: ['households', 'h2', 'today', '2026-12-08'],
  plant1: ['plants', 'p1'],
  plant2: ['plants', 'p2'],
} satisfies Record<string, QueryKey>;
type Name = keyof typeof keys;

function setup() {
  // gcTime を無限にして、使われなくなったキャッシュを消すタイマーを作らない（Jest が終わらなくなるため）
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: Infinity } } });
  for (const key of Object.values(keys)) queryClient.setQueryData(key, {});
  const sync = createCacheSync(queryClient);
  /** 取り直しの対象になったデータの名前 */
  const invalidated = () =>
    (Object.keys(keys) as Name[]).filter((name) => queryClient.getQueryState(keys[name])?.isInvalidated);
  /** キャッシュから消えたデータの名前 */
  const removed = () => (Object.keys(keys) as Name[]).filter((name) => !queryClient.getQueryState(keys[name]));
  return { queryClient, sync, invalidated, removed };
}

const changed = (over: Partial<ChangedMessage>): ChangedMessage => ({
  type: 'changed',
  householdId: 'h1',
  version: 1,
  entity: 'task',
  entityId: 't1',
  op: 'updated',
  ...over,
});

describe('changed（変更イベント）', () => {
  it('記録が変わったら、その世帯のデータとその植物の詳細を取り直し、ほかの世帯・植物・世帯の一覧はそのまま', async () => {
    const { sync, invalidated } = setup();
    await sync.changed(changed({ entity: 'record', plantId: 'p1' }));
    expect(invalidated()).toEqual(['today1', 'plantList1', 'members1', 'plant1']);
  });

  it('メンバーが変わったら、世帯の一覧（名前・ロール）も取り直す', async () => {
    const { sync, invalidated } = setup();
    await sync.changed(changed({ entity: 'member', op: 'updated' }));
    expect(invalidated()).toEqual(['households', 'today1', 'plantList1', 'members1']);
  });

  it('予報が変わったら（weather）、その世帯の今日やること一覧などを取り直し、植物の詳細と世帯の一覧はそのまま（weather-advice 要件7-8）', async () => {
    const { sync, invalidated } = setup();
    await sync.changed(changed({ entity: 'weather', entityId: 'h1', op: 'updated' }));
    expect(invalidated()).toEqual(['today1', 'plantList1', 'members1']);
  });

  it('世帯が変わったら（地域・天気の状態）、世帯の一覧（地域の行の天気の状態）と今日やること一覧を取り直す（weather-advice 要件1-5）', async () => {
    const { sync, invalidated } = setup();
    await sync.changed(changed({ entity: 'household', entityId: 'h1', op: 'updated' }));
    expect(invalidated()).toEqual(['households', 'today1', 'plantList1', 'members1']);
  });

  it('知らない種類の変更でも、その世帯のデータを取り直すだけで、ほかには広げない（新しいサーバーとの組み合わせのため）', async () => {
    const { sync, invalidated } = setup();
    await sync.changed(changed({ entity: 'something_new', entityId: 'x1' }));
    expect(invalidated()).toEqual(['today1', 'plantList1', 'members1']);
  });

  it('同じ番号・古い番号のイベントは、もう取り込んだので何もしない', async () => {
    const { queryClient, sync, invalidated } = setup();
    await sync.changed(changed({ version: 5, entity: 'record', plantId: 'p1' }));
    await queryClient.resetQueries();
    for (const key of Object.values(keys)) queryClient.setQueryData(key, {});

    expect(sync.changed(changed({ version: 5, entity: 'record', plantId: 'p1' }))).toBeNull();
    expect(sync.changed(changed({ version: 4, entity: 'record', plantId: 'p1' }))).toBeNull();
    expect(invalidated()).toEqual([]);
  });

  it('番号が飛んだら、取りこぼしがあるので、その世帯のデータと植物の詳細すべてと世帯の一覧を取り直す', async () => {
    const { queryClient, sync, invalidated } = setup();
    await sync.changed(changed({ version: 5, entity: 'record', plantId: 'p1' }));
    for (const key of Object.values(keys)) queryClient.setQueryData(key, {});

    await sync.changed(changed({ version: 7, entity: 'record', plantId: 'p1' }));
    expect(invalidated()).toEqual(['households', 'today1', 'plantList1', 'members1', 'plant1', 'plant2']);
  });
});

describe('subscribed（購読できたとき）', () => {
  it('切れていたあいだの変更を取り込むため、世帯のデータをすべて取り直す', async () => {
    const { sync, invalidated } = setup();
    await sync.subscribed(['h2']);
    expect(invalidated()).toEqual(['households', 'today2', 'plant1', 'plant2']);
  });

  it('番号を忘れるので、つなぎ直したあとの最初のイベントは、番号が離れていても取りこぼしとしない', async () => {
    const { queryClient, sync, invalidated } = setup();
    await sync.changed(changed({ version: 5 }));
    await sync.subscribed(['h1']);
    for (const key of Object.values(keys)) queryClient.setQueryData(key, {});

    await sync.changed(changed({ version: 20, entity: 'record', plantId: 'p1' }));
    expect(invalidated()).toEqual(['today1', 'plantList1', 'members1', 'plant1']);
  });
});

describe('roleChanged（自分のロールが変わったとき）', () => {
  it('ロールは世帯の一覧から出すので、世帯の一覧とメンバーを取り直す（操作の出し分けが変わる。要件4-6）', async () => {
    const { sync, invalidated } = setup();
    await sync.roleChanged('h1');
    expect(invalidated()).toEqual(['households', 'members1']);
  });
});

describe('revoked（世帯から外されたとき）', () => {
  it('その世帯のデータをキャッシュから消し、世帯の一覧を取り直す（要件4-7）', async () => {
    const { sync, invalidated, removed } = setup();
    await sync.revoked('h1');
    expect(removed()).toEqual(['today1', 'plantList1', 'members1']);
    expect(invalidated()).toEqual(['households']);
  });

  it('番号を忘れるので、また参加したあとの最初のイベントは、そのまま取り込む', async () => {
    const { queryClient, sync, invalidated } = setup();
    await sync.changed(changed({ version: 5 }));
    await sync.revoked('h1');
    for (const key of Object.values(keys)) queryClient.setQueryData(key, {});

    await sync.changed(changed({ version: 2, entity: 'record', plantId: 'p1' }));
    expect(invalidated()).toEqual(['today1', 'plantList1', 'members1', 'plant1']);
  });
});

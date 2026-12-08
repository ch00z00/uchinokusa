import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import { api } from '@/api';

import type { TodayList } from '../todayList';
import { useCompleteTask, useCompleteTasks, useSkipTask } from '../useCompletion';

// API だけを差し替え、TanStack Query のキャッシュは本物を使う（楽観的な反映と巻き戻しを、キャッシュの中身で確かめる）
jest.mock('@/api', () => ({
  api: { POST: jest.fn() },
  unwrap: jest.requireActual('@/api/client').unwrap,
}));
const post = api.POST as jest.Mock;

const householdId = 'H1';
const todayKey = ['households', householdId, 'today', '2026-12-01'];
const list = {
  date: '2026-12-01',
  items: [{ task: { id: 'T1' } }, { task: { id: 'T2' } }, { task: { id: 'T3' } }],
} as unknown as TodayList;

/** openapi-fetch の結果の形。ok でなければ、unwrap が ApiError にして投げる */
const respond = (status: number, body: unknown) => ({
  data: status < 300 ? body : undefined,
  error: status < 300 ? undefined : body,
  response: { ok: status < 300, status } as Response,
});

/** 応答を、テストから好きなときに返せるようにする（返す前の、楽観的に外した状態を見るため） */
function deferred() {
  let resolve!: (value: unknown) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function setup() {
  // gcTime を無限にして、使われなくなったキャッシュを消すタイマーを作らない（Jest が終わらなくなるため）
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false, gcTime: Infinity }, mutations: { retry: false, gcTime: Infinity } },
  });
  queryClient.setQueryData(todayKey, list);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  const taskIds = () => queryClient.getQueryData<TodayList>(todayKey)?.items.map((i) => i.task.id);
  return { queryClient, wrapper, taskIds };
}

beforeEach(() => post.mockReset());

describe('useCompleteTask（要件10-1・11-2・20-5）', () => {
  it('押した直後に今日やることの一覧から外し、成功したら外したままにして、世帯のデータを取り直す', async () => {
    const { queryClient, wrapper, taskIds } = setup();
    const response = deferred();
    post.mockReturnValue(response.promise);
    const invalidate = jest.spyOn(queryClient, 'invalidateQueries');
    const { result } = await renderHook(() => useCompleteTask(householdId), { wrapper });

    await act(() => result.current.mutate({ taskId: 'T2', cycleSeq: 1 }));
    await waitFor(() => expect(taskIds()).toEqual(['T1', 'T3']));

    await act(async () => response.resolve(respond(201, { recordId: 'R1' })));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(taskIds()).toEqual(['T1', 'T3']);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['households', householdId] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['plants'] });
  });

  it('ほかのメンバーが先に完了していた（409）ら、一覧を元に戻す', async () => {
    const { wrapper, taskIds } = setup();
    const response = deferred();
    post.mockReturnValue(response.promise);
    const { result } = await renderHook(() => useCompleteTask(householdId), { wrapper });

    await act(() => result.current.mutate({ taskId: 'T2', cycleSeq: 1 }));
    await waitFor(() => expect(taskIds()).toEqual(['T1', 'T3']));

    await act(async () => response.resolve(respond(409, { code: 'already_completed', message: 'x' })));
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error).toMatchObject({ code: 'already_completed' });
    expect(taskIds()).toEqual(['T1', 'T2', 'T3']);
  });

  it('通信できなかったら、一覧を元に戻す', async () => {
    const { wrapper, taskIds } = setup();
    const response = deferred();
    post.mockReturnValue(response.promise);
    const { result } = await renderHook(() => useCompleteTask(householdId), { wrapper });

    await act(() => result.current.mutate({ taskId: 'T1', cycleSeq: 1 }));
    await waitFor(() => expect(taskIds()).toEqual(['T2', 'T3']));

    await act(async () => response.reject(new TypeError('Network request failed')));
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(result.current.error).toMatchObject({ code: 'network' });
    expect(taskIds()).toEqual(['T1', 'T2', 'T3']);
  });
});

describe('useSkipTask（要件10-6）', () => {
  it('完了と同じく、押した直後に外し、失敗したら元に戻す', async () => {
    const { wrapper, taskIds } = setup();
    const response = deferred();
    post.mockReturnValue(response.promise);
    const { result } = await renderHook(() => useSkipTask(householdId), { wrapper });

    await act(() => result.current.mutate({ taskId: 'T3', body: { cycleSeq: 1, reason: 'rain' } as never }));
    await waitFor(() => expect(taskIds()).toEqual(['T1', 'T2']));

    await act(async () => response.reject(new TypeError('Network request failed')));
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(taskIds()).toEqual(['T1', 'T2', 'T3']);
  });
});

describe('useCompleteTasks（要件10-9）', () => {
  it('選んだタスクをまとめて外し、通信できなかったら、すべて元に戻す', async () => {
    const { wrapper, taskIds } = setup();
    const response = deferred();
    post.mockReturnValue(response.promise);
    const { result } = await renderHook(() => useCompleteTasks(householdId), { wrapper });

    await act(() =>
      result.current.mutate([
        { taskId: 'T1', cycleSeq: 1 },
        { taskId: 'T3', cycleSeq: 2 },
      ]),
    );
    await waitFor(() => expect(taskIds()).toEqual(['T2']));

    await act(async () => response.reject(new TypeError('Network request failed')));
    await waitFor(() => expect(result.current.isError).toBe(true));
    expect(taskIds()).toEqual(['T1', 'T2', 'T3']);
  });
});

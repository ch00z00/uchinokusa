import { fireEvent, render, screen } from '@testing-library/react-native';
import type { ReactNode } from 'react';

import '@/i18n';
import TodayScreen from '@/app/(app)/(tabs)/today';
import type { Role } from '@/features/household/permissions';
import type { TodayItem, TodayList } from '@/features/today/todayList';

// 閲覧者のときに、今日やることの画面に記録の操作（完了・長押しのメニュー・植物の登録）が出ないこと（要件4-5）。
// データの取得と画面の移動だけを差し替え、画面と部品はそのまま描く

let mockRole: Role = 'editor';
let mockToday: TodayList;
let mockPlantCount = 1;
let mockWeatherStatus = 'active';
const mockDismiss = jest.fn();
const mockAccept = jest.fn();

jest.mock('@/features/household/SelectedHouseholdProvider', () => ({
  useSelectedHousehold: () => ({
    state: {
      status: 'selected',
      household: { id: 'H1', name: '自宅', role: mockRole, weatherStatus: mockWeatherStatus },
    },
  }),
}));
jest.mock('@/features/today/useToday', () => ({
  useToday: () => ({ data: mockToday, isError: false, refetch: jest.fn() }),
  useTodayGrouping: () => ['date', jest.fn()],
}));
jest.mock('@/features/today/useCompletionFlow', () => ({
  useCompletionFlow: () => ({ complete: jest.fn(), completeMany: jest.fn(), batchPending: false }),
}));
jest.mock('@/features/suggestion/useSuggestions', () => ({
  useDismissSuggestion: () => ({ mutateAsync: mockDismiss, isPending: false }),
  useAcceptSuggestion: () => ({ mutateAsync: mockAccept, isPending: false }),
}));
jest.mock('@tanstack/react-query', () => ({
  useQueryClient: () => ({ invalidateQueries: jest.fn() }),
}));
jest.mock('@/components/Toast', () => ({ useToast: () => ({ show: jest.fn() }) }));
jest.mock('@react-native-async-storage/async-storage', () =>
  jest.requireActual('@react-native-async-storage/async-storage/jest/async-storage-mock'),
);
jest.mock('@/features/plant/usePlants', () => ({
  usePlants: () => ({ data: Array.from({ length: mockPlantCount }, (_, i) => ({ id: `P${i}` })) }),
}));
jest.mock(
  'react-native-safe-area-context',
  () => jest.requireActual('react-native-safe-area-context/jest/mock').default,
);
// ヘッダー（Stack.Screen）は描かない
jest.mock('expo-router', () => ({
  Stack: { Screen: () => null },
  router: { push: jest.fn(), dismissTo: jest.fn() },
}));
jest.mock('expo-symbols', () => ({ SymbolView: () => null }));
// iOS の長押しのメニュー（MenuView）は、項目の名前を文字で出して確かめる
jest.mock('@expo/ui/community/menu', () => {
  const { Text } = jest.requireActual<typeof import('react-native')>('react-native');
  return {
    MenuView: ({ children, actions }: { children: ReactNode; actions: { id: string; title: string }[] }) => (
      <>
        {children}
        {actions.map((a) => (
          <Text key={a.id}>{a.title}</Text>
        ))}
      </>
    ),
  };
});

// 画面の中の切り替え（OS のセグメント）は、各セグメントを読み上げの名前つきのタブにして確かめる
jest.mock('@/components/SegmentTabs', () => {
  const { Pressable } = jest.requireActual<typeof import('react-native')>('react-native');
  return {
    SegmentTabs: ({
      tabs,
      selected,
      onChange,
    }: {
      tabs: { key: string; label: string; count?: number }[];
      selected: string;
      onChange: (key: string) => void;
    }) => (
      <>
        {tabs.map((tab) => (
          <Pressable
            key={tab.key}
            accessibilityRole="tab"
            accessibilityLabel={`${tab.label}、${tab.count ?? 0}件`}
            accessibilityState={{ selected: tab.key === selected }}
            onPress={() => onChange(tab.key)}
          />
        ))}
      </>
    ),
  };
});

const item = (id: string, plantName: string): TodayItem =>
  ({
    task: {
      id,
      plantId: `P${id}`,
      kind: 'watering',
      interval: { value: 7, unit: 'day' },
      seasonalIntervals: {},
      cycleSeq: 1,
      status: 'active',
      createdAt: '2026-11-01T00:00:00Z',
      nextDueOn: '2026-12-08',
    },
    plant: { id: `P${id}`, name: plantName },
    overdueDays: 0,
    suggestions: [],
  }) as TodayItem;

const withTasks: TodayList = {
  date: '2026-12-08',
  items: [item('T1', 'モンステラ'), item('T2', 'ポトス')],
  plantAdvice: [],
  householdAdvice: [],
};
const empty: TodayList = { date: '2026-12-08', items: [], plantAdvice: [], householdAdvice: [] };

beforeEach(() => {
  mockRole = 'editor';
  mockToday = withTasks;
  mockPlantCount = 1;
  mockWeatherStatus = 'active';
  mockDismiss.mockReset();
  mockAccept.mockReset();
});

describe('今日やること（TODAY-01）の、ロールによる操作の出し分け', () => {
  it('編集者には、タスクごとに完了のボタンと、長押しのメニューが出る', async () => {
    await render(<TodayScreen />);
    expect(screen.getByText('モンステラ')).toBeOnTheScreen();
    expect(screen.getAllByLabelText('水やりを完了')).toHaveLength(2);
    expect(screen.getAllByText('まとめて選択')).toHaveLength(2);
  });

  it('編集者には、長押しのメニューと同じ操作が、読み上げのアクションにも出る', async () => {
    await render(<TodayScreen />);
    const card = screen.getAllByHintText('植物の詳細を開きます')[0];
    expect(card.props.accessibilityActions.map((a: { label: string }) => a.label)).toEqual([
      'スキップ',
      '実施日を変えて記録',
      'まとめて選択',
    ]);
  });

  it('閲覧者には、タスクは見えるが、完了のボタンと長押しのメニューは出ない', async () => {
    mockRole = 'viewer';
    await render(<TodayScreen />);
    expect(screen.getByText('モンステラ')).toBeOnTheScreen();
    expect(screen.getByText('ポトス')).toBeOnTheScreen();
    expect(screen.queryAllByLabelText('水やりを完了')).toHaveLength(0);
    expect(screen.queryAllByText('まとめて選択')).toHaveLength(0);
    expect(screen.queryAllByText('スキップ')).toHaveLength(0);
    expect(screen.getAllByHintText('植物の詳細を開きます')[0].props.accessibilityActions).toBeUndefined();
  });

  it('植物がないとき、編集者には植物の登録のボタンが出て、閲覧者には出ない', async () => {
    mockToday = empty;
    mockPlantCount = 0;
    await render(<TodayScreen />);
    expect(screen.getByText('植物を登録')).toBeOnTheScreen();

    mockRole = 'viewer';
    await render(<TodayScreen />);
    expect(screen.queryByText('植物を登録')).toBeNull();
    expect(screen.getByText('世帯に植物が登録されると、その日のお手入れがここに並びます')).toBeOnTheScreen();
  });
});

describe('今日やること（TODAY-01）の、今日の天気（weather-advice 要件3）', () => {
  it('天気があれば、日付の下に天気のカードを出す', async () => {
    mockToday = {
      ...withTasks,
      weather: {
        label: '東京都 世田谷区',
        date: '2026-12-08',
        weatherCode: 61,
        tempMaxC: 10,
        tempMinC: 4,
        precipProbability: 80,
        fetchedAt: '2026-12-08T00:00:00Z',
        stale: false,
        provider: 'open-meteo',
      },
    };
    await render(<TodayScreen />);
    expect(screen.getByLabelText(/^今日の天気、雨、/)).toBeOnTheScreen();
    expect(screen.getByText('東京都 世田谷区', { includeHiddenElements: true })).toBeOnTheScreen();
    expect(screen.getByText('モンステラ')).toBeOnTheScreen();
  });

  it('天気がなければ、カードを出さずに一覧だけを出す', async () => {
    await render(<TodayScreen />);
    expect(screen.queryByLabelText(/^今日の天気/)).toBeNull();
    expect(screen.getByText('モンステラ')).toBeOnTheScreen();
  });

  it('今日やることがなくても、天気は出す', async () => {
    mockToday = {
      ...empty,
      weather: {
        label: '東京都 世田谷区',
        date: '2026-12-08',
        weatherCode: 0,
        fetchedAt: '2026-12-08T00:00:00Z',
        stale: false,
        provider: 'open-meteo',
      },
    };
    await render(<TodayScreen />);
    expect(screen.getByLabelText(/^今日の天気、快晴/)).toBeOnTheScreen();
    expect(screen.getByText('今日のお手入れはありません')).toBeOnTheScreen();
  });
});

describe('ホーム（TODAY-01）の、天気にあわせた提案（weather-advice 要件7-4・1-8）', () => {
  const heat = {
    plantId: 'P9',
    plantName: 'オリーブ',
    suggestion: {
      id: 'S1',
      plantId: 'P9',
      providerId: 'weather.v1',
      kind: 'do' as const,
      action: 'info' as const,
      messageKey: 'weather.heat_outdoor',
      messageParams: {},
      reasonKey: 'weather.heat_outdoor.reason',
      reasonParams: { tempMax: 36, threshold: 35 },
      validFrom: '2026-12-08',
      status: 'pending' as const,
    },
  };

  it('タブに件数を出し、最初はタスクだけを出す（提案は「提案」のタブに分ける）', async () => {
    mockToday = { ...withTasks, plantAdvice: [heat] };
    await render(<TodayScreen />);
    expect(screen.getByRole('tab', { name: 'お手入れ、2件' })).toBeOnTheScreen();
    expect(screen.getByRole('tab', { name: '提案、1件' })).toBeOnTheScreen();
    expect(screen.getByText('モンステラ')).toBeOnTheScreen();
    expect(screen.queryByText('オリーブを日陰に移しましょう')).toBeNull();
  });

  it('「提案」のタブで、タスクに結びつかない提案を植物の名前と理由つきで出し、編集者は見送れる', async () => {
    mockToday = { ...withTasks, plantAdvice: [heat] };
    await render(<TodayScreen />);
    await fireEvent.press(screen.getByRole('tab', { name: '提案、1件' }));
    expect(screen.queryByText('モンステラ')).toBeNull();
    expect(screen.getByText('オリーブを日陰に移しましょう')).toBeOnTheScreen();
    expect(screen.getByText(/今日の最高気温は36℃の予報です/)).toBeOnTheScreen();
    await fireEvent.press(screen.getByText('見送る'));
    expect(mockDismiss).toHaveBeenCalledWith('S1');
  });

  it('「提案」のタブで、編集者は「やった」を押すと、提案を採用として記録する', async () => {
    mockToday = { ...withTasks, plantAdvice: [heat] };
    await render(<TodayScreen />);
    await fireEvent.press(screen.getByRole('tab', { name: '提案、1件' }));
    await fireEvent.press(screen.getByText('やった'));
    expect(mockAccept).toHaveBeenCalledWith({ suggestionId: 'S1' });
  });

  it('閲覧者には、提案は見えるが見送るボタンは出ない', async () => {
    mockRole = 'viewer';
    mockToday = { ...withTasks, plantAdvice: [heat] };
    await render(<TodayScreen />);
    await fireEvent.press(screen.getByRole('tab', { name: '提案、1件' }));
    expect(screen.getByText('オリーブを日陰に移しましょう')).toBeOnTheScreen();
    expect(screen.queryByText('見送る')).toBeNull();
    expect(screen.queryByText('やった')).toBeNull();
  });

  it('提案がなければ、「提案」のタブに、ないことを出す', async () => {
    await render(<TodayScreen />);
    await fireEvent.press(screen.getByRole('tab', { name: '提案、0件' }));
    expect(screen.getByText('今日の提案はありません')).toBeOnTheScreen();
  });

  it('市区町村が未設定なら、オーナーに案内を出し、閉じると消える', async () => {
    mockRole = 'owner';
    mockWeatherStatus = 'region_incomplete';
    await render(<TodayScreen />);
    expect(await screen.findByText('市区町村を入れると、天気にあわせた提案が出ます')).toBeOnTheScreen();
    expect(screen.getByText('地域を入れる')).toBeOnTheScreen();
    await fireEvent.press(screen.getByLabelText('案内を閉じる'));
    expect(screen.queryByText('市区町村を入れると、天気にあわせた提案が出ます')).toBeNull();
  });

  it('地域の天気が見つからなければ、直すように案内する', async () => {
    mockRole = 'owner';
    mockWeatherStatus = 'place_not_found';
    await render(<TodayScreen />);
    expect(await screen.findByText('地域を直す')).toBeOnTheScreen();
  });

  it('編集者には、地域が足りなくても案内を出さない（地域を直せるのはオーナーだけ）', async () => {
    mockWeatherStatus = 'region_incomplete';
    await render(<TodayScreen />);
    expect(screen.queryByText('地域を入れる')).toBeNull();
  });
});

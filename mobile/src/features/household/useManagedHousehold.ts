import { useLocalSearchParams } from 'expo-router';

import { useSelectedHousehold } from './SelectedHouseholdProvider';
import { useHouseholds, type Household } from './useHouseholds';

/**
 * 設定で管理している世帯（HH-01 から先の画面。19.4）。設定の世帯のカードから `householdId` で指定して開くので、
 * 表示中の世帯（ヘッダーで選んでいる世帯）とは限らない。`householdId` がなければ、表示中の世帯を使う。
 * 世帯から抜けた・消えたなど、見つからなければ undefined
 */
export function useManagedHousehold(): Household | undefined {
  const { householdId } = useLocalSearchParams<{ householdId?: string }>();
  const { state } = useSelectedHousehold();
  const households = useHouseholds();
  if (householdId) return households.data?.find((h) => h.id === householdId);
  return state.status === 'selected' ? state.household : undefined;
}

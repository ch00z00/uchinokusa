import { Stack } from 'expo-router';
import { useTranslation } from 'react-i18next';

import { householdSwitcherOptions } from '@/features/household/HouseholdSwitcher';

export default function TodayLayout() {
  const { t } = useTranslation();
  return (
    <Stack>
      <Stack.Screen
        name="index"
        options={{
          // ホーム（2026-12-18 に「今日」から改めた）。見出しは置かず、ヘッダーの中央にアプリ名を出す
          // （のちにロゴに差し替える。それまでは文字）。日付は、一覧の先頭に大きく出す
          title: t('today.title'),
          headerTitleStyle: { fontWeight: '700' },
          // 選択中の世帯名。押すと世帯の切り替え（HH-10）。設定は、タブバーの「設定」から開く
          ...householdSwitcherOptions,
        }}
      />
    </Stack>
  );
}

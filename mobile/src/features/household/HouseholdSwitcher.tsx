import { Link } from 'expo-router';
import type { NativeStackNavigationOptions } from 'expo-router/build/react-navigation/native-stack/types';
import { useTranslation } from 'react-i18next';
import { SymbolView } from 'expo-symbols';
import { Pressable, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { useHeaderHitArea } from '@/components/HeaderTextButton';
import { useTheme } from '@/theme';

import { useSelectedHousehold } from './SelectedHouseholdProvider';

/**
 * タブの画面のヘッダーの左に置く、選択中の世帯名（screen-inventory.md の HouseholdSwitcher）。
 * 押すと世帯の切り替え（HH-10）を開く。世帯が1つだけのときも出す
 */
export function HouseholdSwitcher() {
  const { t } = useTranslation();
  const theme = useTheme();
  const hitArea = useHeaderHitArea();
  const { state } = useSelectedHousehold();
  if (state.status !== 'selected') return null;
  return (
    <Link href="/households/switch" asChild>
      <Pressable
        accessibilityRole="button"
        accessibilityHint={t('household.switcher.hint')}
        // 押せる領域は 44pt 以上（ネイティブのヘッダーでは hitSlop が効かない。useHeaderHitArea）。
        // Link の asChild にはスタイルの配列を渡せないので、1つのオブジェクトにする
        style={{ ...hitArea, maxWidth: 200, alignItems: 'flex-start' }}
      >
        {/* 世帯名は文字の色で、切り替えられることは右の下向きの山形（OS のシンボル）で示す。
            文字の「▾」をやめて、iOS の標準の切り替えの見た目に近づけた（2026-12-18 にユーザーが指示） */}
        <View style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.xs }}>
          <AppText variant="headline" numberOfLines={1} style={{ flexShrink: 1 }}>
            {state.household.name}
          </AppText>
          <SymbolView
            name={{ ios: 'chevron.down', android: 'expand_more' }}
            size={theme.size.icon.xs}
            weight="bold"
            tintColor={theme.color.accent.default}
            style={{ width: theme.size.icon.xs, height: theme.size.icon.xs }}
          />
        </View>
      </Pressable>
    </Link>
  );
}

/**
 * タブの画面のヘッダーの左に世帯名を出す設定。
 * iOS 26 はヘッダーのボタンにガラスの背景を付けるが、世帯名は見出しの一部として見せたいので、背景を消す
 */
export const householdSwitcherOptions: NativeStackNavigationOptions = {
  // Android と iOS 26 より前
  headerLeft: () => <HouseholdSwitcher />,
  // iOS では headerLeft の代わりにこちらが使われる
  unstable_headerLeftItems: () => [{ type: 'custom', element: <HouseholdSwitcher />, hidesSharedBackground: true }],
};

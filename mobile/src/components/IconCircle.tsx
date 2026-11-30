import { SymbolView } from 'expo-symbols';
import { View } from 'react-native';

import { useTheme } from '@/theme';

type Props = {
  /** iOS は SF Symbols、Android は Material Symbols の名前 */
  symbol: { ios: string; android: string };
};

/**
 * アイコンの円（アプリの層。foundations.md の 5章の IconCircle。19.4）。accent/subtle の円に accent のシンボル。
 * 家・アクションなど、作業の種類ではないアイコンに使う（作業の種類は CareKindCircle）
 */
export function IconCircle({ symbol }: Props) {
  const theme = useTheme();
  return (
    <View
      style={{
        width: theme.size.icon.xl,
        height: theme.size.icon.xl,
        borderRadius: theme.radius.full,
        backgroundColor: theme.color.accent.subtle,
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      <SymbolView
        name={symbol as never}
        size={theme.size.icon.md}
        tintColor={theme.color.accent.default}
        style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
        accessibilityElementsHidden
        importantForAccessibility="no-hide-descendants"
      />
    </View>
  );
}

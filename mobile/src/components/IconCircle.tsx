import { SymbolView } from 'expo-symbols';
import { View } from 'react-native';

import { useTheme } from '@/theme';

type Props = {
  /** iOS は SF Symbols、Android は Material Symbols の名前 */
  symbol: { ios: string; android: string };
  /** md：カードの先頭（40pt）。lg：画面の上のまとめ（植物のまとめなど。56pt） */
  size?: 'md' | 'lg';
  /** 直径を直接決める（隣の内容の高さに合わせるときなど）。size より優先し、シンボルは直径の半分にする */
  diameter?: number;
};

/**
 * アイコンの円（アプリの層。foundations.md の 5章の IconCircle。19.4）。accent/subtle の円に accent のシンボル。
 * 家・アクションなど、作業の種類ではないアイコンに使う（作業の種類は CareKindCircle）
 */
export function IconCircle({ symbol, size = 'md', diameter }: Props) {
  const theme = useTheme();
  const circle = diameter ?? (size === 'lg' ? theme.size.icon.xl + theme.space.lg : theme.size.icon.xl);
  const icon =
    diameter !== undefined ? Math.round(diameter / 2) : size === 'lg' ? theme.size.icon.lg : theme.size.icon.md;
  return (
    <View
      style={{
        width: circle,
        height: circle,
        borderRadius: theme.radius.full,
        backgroundColor: theme.color.accent.subtle,
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      <SymbolView
        name={symbol as never}
        size={icon}
        tintColor={theme.color.accent.default}
        style={{ width: icon, height: icon }}
        accessibilityElementsHidden
        importantForAccessibility="no-hide-descendants"
      />
    </View>
  );
}

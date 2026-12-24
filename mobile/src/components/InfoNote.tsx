import { SymbolView } from 'expo-symbols';
import type { ReactNode } from 'react';
import { View, type StyleProp, type ViewStyle } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

type Props = {
  children: ReactNode;
  style?: StyleProp<ViewStyle>;
};

/**
 * 注意書き（操作の補足・説明。アプリの層。foundations.md の 5章）。
 * 先頭に丸 i（info.circle）を置き、「情報（info）である」ことをはっきり見せる（2026-12-23 にユーザーが指示）。
 * 文字は text/footnote・color/text/secondary。エラーの文（color/danger）と、状態の表示（天気の準備中など）には使わない
 */
export function InfoNote({ children, style }: Props) {
  const theme = useTheme();
  const iconSize = theme.size.icon.sm;
  return (
    <View style={[{ flexDirection: 'row', alignItems: 'flex-start', gap: theme.space.xs }, style]}>
      {/* 1行目の文字の高さの中央にそろえる */}
      <View style={{ height: theme.text.footnote.lineHeight, justifyContent: 'center' }}>
        <SymbolView
          name={{ ios: 'info.circle', android: 'info' }}
          size={iconSize}
          tintColor={theme.color.text.secondary}
          style={{ width: iconSize, height: iconSize }}
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        />
      </View>
      <AppText variant="footnote" color="secondary" style={{ flex: 1 }}>
        {children}
      </AppText>
    </View>
  );
}

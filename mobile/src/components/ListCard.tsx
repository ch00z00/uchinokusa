import type { ReactNode } from 'react';
import { View } from 'react-native';

import { useTheme } from '@/theme';

/**
 * 行をまとめるカード（アプリの層。foundations.md の 5章の ListCard）。中の行（ListRow の card でないもの）は、
 * 行の下の線で分かれる。設定のアプリのカード・スキップの理由・植物の詳細のお手入れで使う（2026-12-25 にユーザーが指示）
 */
export function ListCard({ children }: { children: ReactNode }) {
  const theme = useTheme();
  return (
    <View
      style={{
        marginHorizontal: theme.space.lg,
        borderRadius: theme.radius.lg,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
        backgroundColor: theme.color.bg.surface,
        overflow: 'hidden',
      }}
    >
      {children}
    </View>
  );
}

import { View, type StyleProp, type ViewStyle } from 'react-native';

import { useTheme } from '@/theme';

/**
 * 区切りの線（foundations.md の 5章の Divider）。`border/subtle` の `borderWidth/hairline`。
 * まとまりの間を分けるときに使う（季節ごとの間隔の間、フォームと下の操作の間、ホームの日付の下など。2026-12-23）
 */
export function Divider({ style }: { style?: StyleProp<ViewStyle> }) {
  const theme = useTheme();
  return (
    <View
      accessible={false}
      importantForAccessibility="no"
      style={[{ height: theme.borderWidth.hairline, backgroundColor: theme.color.border.subtle }, style]}
    />
  );
}

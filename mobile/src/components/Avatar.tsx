import { View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

type Props = {
  name: string;
  /** md：一覧の項目（直径 icon/xl）、lg：プロフィールのまとめ（直径 icon/xl＋space/lg） */
  size?: 'md' | 'lg';
};

/**
 * アバター（アプリの層。foundations.md の 5章の Avatar。19.4）。写真の機能がない（MVP）ので、名前の最初の1文字を
 * accent/subtle の円に accent の文字で出す。読み上げでは名前のほうを読ませる
 */
export function Avatar({ name, size = 'md' }: Props) {
  const theme = useTheme();
  // 絵文字など、2つの符号でできた文字も1文字として切り出す
  const initial = [...name.trim()][0] ?? '';
  const diameter = size === 'lg' ? theme.size.icon.xl + theme.space.lg : theme.size.icon.xl;
  return (
    <View
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
      style={{
        width: diameter,
        height: diameter,
        borderRadius: theme.radius.full,
        backgroundColor: theme.color.accent.subtle,
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      <AppText variant={size === 'lg' ? 'title2' : 'headline'} color="accent">
        {initial}
      </AppText>
    </View>
  );
}

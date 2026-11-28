import { SymbolView } from 'expo-symbols';
import { View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

type Props = {
  name: string;
  /** initial：名前の最初の1文字（設定のプロフィール）、person：人のアイコン（メンバーの一覧） */
  kind?: 'initial' | 'person';
  /** md：一覧の項目（直径 icon/xl）、lg：プロフィールのまとめ（直径 icon/xl＋space/lg） */
  size?: 'md' | 'lg';
};

/**
 * アバター（アプリの層。foundations.md の 5章の Avatar。19.4）。写真の機能がない（MVP）ので、名前の最初の1文字か人のアイコンを
 * accent/subtle の円に accent の色で出す。読み上げでは名前のほうを読ませる
 */
export function Avatar({ name, kind = 'initial', size = 'md' }: Props) {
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
      {kind === 'person' ? (
        <SymbolView
          name={{ ios: 'person.fill', android: 'person' }}
          size={theme.size.icon.md}
          tintColor={theme.color.accent.default}
          style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
        />
      ) : (
        <AppText variant={size === 'lg' ? 'title2' : 'headline'} color="accent">
          {initial}
        </AppText>
      )}
    </View>
  );
}

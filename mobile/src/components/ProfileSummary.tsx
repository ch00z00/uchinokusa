import { View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

type Props = {
  displayName: string;
  /** 表示名の下の補足（「Apple でサインイン中」など） */
  detail?: string;
};

/**
 * プロフィールのまとめ（アプリの層。foundations.md の 5章の ProfileSummary。SET-01。19.4）。
 * 左にアバター、右に表示名と補足。写真の機能がない（MVP）ので、アバターは表示名の最初の1文字
 */
export function ProfileSummary({ displayName, detail }: Props) {
  const theme = useTheme();
  // 絵文字など、2つの符号でできた文字も1文字として切り出す
  const initial = [...displayName.trim()][0] ?? '';
  const size = theme.size.icon.xl + theme.space.lg;
  return (
    <View
      style={{
        flexDirection: 'row',
        alignItems: 'center',
        gap: theme.space.md,
        marginHorizontal: theme.space.lg,
        padding: theme.space.lg,
        borderRadius: theme.radius.lg,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
        backgroundColor: theme.color.bg.surface,
      }}
    >
      <View
        accessibilityElementsHidden
        importantForAccessibility="no-hide-descendants"
        style={{
          width: size,
          height: size,
          borderRadius: theme.radius.full,
          backgroundColor: theme.color.accent.subtle,
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <AppText variant="title2" color="accent">
          {initial}
        </AppText>
      </View>
      <View style={{ flex: 1, gap: theme.space.xs }}>
        <AppText variant="title3" numberOfLines={1}>
          {displayName}
        </AppText>
        {detail && (
          <AppText variant="footnote" color="secondary">
            {detail}
          </AppText>
        )}
      </View>
    </View>
  );
}

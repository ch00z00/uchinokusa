import { View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { Avatar } from './Avatar';

type Props = {
  displayName: string;
  /** 表示名の下の補足（「Apple でサインイン中」など） */
  detail?: string;
};

/**
 * プロフィールのまとめ（アプリの層。foundations.md の 5章の ProfileSummary。SET-01。19.4）。
 * 左にアバター（Avatar）、右に表示名と補足
 */
export function ProfileSummary({ displayName, detail }: Props) {
  const theme = useTheme();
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
      <Avatar name={displayName} size="lg" />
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

import { useTranslation } from 'react-i18next';
import { Pressable, View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { Avatar } from './Avatar';

type Props = {
  displayName: string;
  /** 表示名の下の補足（「Apple でサインイン中」など） */
  detail?: string;
  /** 押したときの操作（プロフィールの編集を開く）。あれば、右に進む印を出し、押している間は地を bg/subtle にする */
  onPress?: () => void;
};

/**
 * プロフィールのまとめ（アプリの層。foundations.md の 5章の ProfileSummary。SET-01。19.4）。
 * 左にアバター（Avatar）、右に表示名と補足。押すとプロフィールの編集（SET-02。2026-12-25）
 */
export function ProfileSummary({ displayName, detail, onPress }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  return (
    <Pressable
      disabled={!onPress}
      onPress={onPress}
      accessibilityRole={onPress ? 'button' : undefined}
      accessibilityLabel={detail ? `${displayName}、${detail}` : displayName}
      accessibilityHint={onPress ? t('profile.edit.action') : undefined}
      style={({ pressed }) => ({
        flexDirection: 'row',
        alignItems: 'center',
        gap: theme.space.md,
        marginHorizontal: theme.space.lg,
        padding: theme.space.lg,
        borderRadius: theme.radius.lg,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
        backgroundColor: pressed ? theme.color.bg.subtle : theme.color.bg.surface,
      })}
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
      {/* 進む印は ListRow の navigates と同じ */}
      {onPress && <AppText color="tertiary">›</AppText>}
    </Pressable>
  );
}

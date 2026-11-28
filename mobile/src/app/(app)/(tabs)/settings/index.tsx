import Constants from 'expo-constants';
import { router } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { useAuth } from '@/auth/AuthProvider';
import { useSignOut } from '@/auth/useSignOut';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { ListRow } from '@/components/ListRow';
import { ProfileSummary } from '@/components/ProfileSummary';
import { useMe } from '@/features/account/useMe';
import { notify } from '@/lib/confirm';
import { useTheme } from '@/theme';

// SET-01 設定のトップ。上にプロフィールのまとめ、その下に世帯の管理、サインアウト、アカウントの削除（19.4）
/** アプリのカードの行の左のアイコン */
function RowIcon({ ios, android }: { ios: string; android: string }) {
  const theme = useTheme();
  return (
    <SymbolView
      name={{ ios, android } as never}
      size={theme.size.icon.md}
      tintColor={theme.color.accent.default}
      style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    />
  );
}

export default function SettingsScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const me = useMe();
  const signOut = useSignOut();
  const auth = useAuth();
  const provider = auth.status === 'signedIn' ? auth.user.provider : null;

  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ paddingVertical: theme.space.lg, gap: theme.space.lg }}
    >
      {me.isPending && <ActivityIndicator color={theme.color.text.secondary} />}
      {me.isError && (
        <View style={{ paddingHorizontal: theme.space.lg, gap: theme.space.md }}>
          <AppText color="secondary">{t(errorMessageKey(me.error))}</AppText>
          <Button title={t('common.retry')} variant="secondary" onPress={() => void me.refetch()} />
        </View>
      )}
      {me.data && (
        <ProfileSummary
          displayName={me.data.displayName}
          detail={provider ? t(`settings.provider.${provider}`) : undefined}
        />
      )}
      {/* 世帯の管理（HH-01）。参加中のすべての世帯は、その先の画面で開閉できるカードで並べる（19.4） */}
      <ListRow
        card
        leading={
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
              name={{ ios: 'house', android: 'home' }}
              size={theme.size.icon.md}
              tintColor={theme.color.accent.default}
              style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
              accessibilityElementsHidden
              importantForAccessibility="no-hide-descendants"
            />
          </View>
        }
        title={t('household.settings.title')}
        subtitle={t('household.settings.lead')}
        navigates
        onPress={() => router.push('/settings/household')}
      />
      {/* アプリのカード（2026-11-29 にユーザーが決定）。通知設定は 18.2 で作るまで準備中 */}
      <View
        style={{
          marginHorizontal: theme.space.lg,
          borderRadius: theme.radius.lg,
          borderWidth: theme.borderWidth.hairline,
          borderColor: theme.color.border.subtle,
          overflow: 'hidden',
        }}
      >
        <ListRow
          leading={<RowIcon ios="bell" android="notifications" />}
          title={t('settings.notifications')}
          detail={t('settings.comingSoon')}
        />
        <ListRow
          leading={<RowIcon ios="icloud" android="cloud_done" />}
          title={t('settings.backup.title')}
          onPress={() => notify(t('settings.backup.title'), t('settings.backup.message'))}
        />
        <ListRow
          leading={<RowIcon ios="questionmark.circle" android="help" />}
          title={t('help.title')}
          navigates
          onPress={() => router.push('/settings/help')}
        />
        <ListRow
          leading={<RowIcon ios="info.circle" android="info" />}
          title={t('settings.version')}
          detail={Constants.expoConfig?.version ?? ''}
        />
      </View>
      <View style={{ paddingHorizontal: theme.space.lg }}>
        <Button
          title={t('settings.signOut')}
          variant="secondary"
          loading={signOut.isPending}
          onPress={() => signOut.mutate()}
        />
      </View>
      {/* SET-04 アカウントの削除（19.2）。いちばん下に置く */}
      <ListRow
        card
        title={t('account.delete.title')}
        destructive
        deleteIcon
        navigates
        onPress={() => router.push('/settings/account-delete')}
      />
    </ScrollView>
  );
}

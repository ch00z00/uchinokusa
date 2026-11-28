import { router } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { authClient } from '@/auth/authClient';
import { useSignOut } from '@/auth/useSignOut';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { ListRow } from '@/components/ListRow';
import { ProfileSummary } from '@/components/ProfileSummary';
import { useMe } from '@/features/account/useMe';
import { useSelectedHousehold } from '@/features/household/SelectedHouseholdProvider';
import { useTheme } from '@/theme';

// SET-01 設定のトップ。上にプロフィールのまとめ、その下に世帯の管理、サインアウト、アカウントの削除（19.4）
export default function SettingsScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const me = useMe();
  const signOut = useSignOut();
  const { state } = useSelectedHousehold();
  const provider = authClient.currentProvider();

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
      {state.status === 'selected' && (
        // 選択中の世帯の管理（HH-01）。家のアイコンと、題名の下に世帯名
        <ListRow
          card
          leading={
            // 家のアイコンは、プロフィールのアバターと同じ accent/subtle の円に入れる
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
          subtitle={state.household.name}
          navigates
          onPress={() => router.push('/settings/household')}
        />
      )}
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
        navigates
        onPress={() => router.push('/settings/account-delete')}
      />
    </ScrollView>
  );
}

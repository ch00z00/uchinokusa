import { router } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { useAuth } from '@/auth/AuthProvider';
import { useSignOut } from '@/auth/useSignOut';
import { AppText } from '@/components/AppText';
import { Badge } from '@/components/Badge';
import { Button } from '@/components/Button';
import { ListRow } from '@/components/ListRow';
import { ProfileSummary } from '@/components/ProfileSummary';
import { useMe } from '@/features/account/useMe';
import { normalizeRole } from '@/features/household/permissions';
import { useSelectedHousehold } from '@/features/household/SelectedHouseholdProvider';
import { useHouseholds } from '@/features/household/useHouseholds';
import { useTheme } from '@/theme';

// SET-01 設定のトップ。上にプロフィールのまとめ、その下に所属するすべての世帯、サインアウト、アカウントの削除（19.4）
export default function SettingsScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const me = useMe();
  const signOut = useSignOut();
  const { state } = useSelectedHousehold();
  const households = useHouseholds();
  const selectedId = state.status === 'selected' ? state.household.id : '';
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
      {households.data && households.data.length > 0 && (
        // 所属するすべての世帯（19.4）。押すとその世帯の管理（HH-01）。表示中の世帯は切り替えない
        <View style={{ gap: theme.space.sm }}>
          <AppText variant="headline" style={{ paddingHorizontal: theme.space.lg }}>
            {t('household.settings.title')}
          </AppText>
          {households.data.map((household) => (
            <ListRow
              key={household.id}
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
              title={household.name}
              subtitle={t(`roles.${normalizeRole(household.role)}`)}
              accessory={
                selectedId === household.id ? <Badge label={t('settings.current')} tone="accent" /> : undefined
              }
              navigates
              onPress={() => router.push({ pathname: '/settings/household', params: { householdId: household.id } })}
            />
          ))}
        </View>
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
        deleteIcon
        navigates
        onPress={() => router.push('/settings/account-delete')}
      />
    </ScrollView>
  );
}

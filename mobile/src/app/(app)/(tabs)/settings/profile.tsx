import { router } from 'expo-router';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { useToast } from '@/components/Toast';
import { ProfileForm } from '@/features/account/ProfileForm';
import { useMe, useUpdateDisplayName } from '@/features/account/useMe';
import { useTheme } from '@/theme';

// SET-02 プロフィールの編集。設定のトップのプロフィールのまとめから開くモーダル（2026-12-25）。いまは表示名だけ
export default function ProfileScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const toast = useToast();
  const me = useMe();
  const update = useUpdateDisplayName();

  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      keyboardShouldPersistTaps="handled"
      keyboardDismissMode="interactive"
      contentContainerStyle={{ padding: theme.space.lg }}
    >
      {me.data ? (
        <ProfileForm
          initialName={me.data.displayName}
          pending={update.isPending}
          error={update.error}
          onSubmit={(displayName) =>
            update.mutate(displayName, {
              onSuccess: () => {
                toast.show(t('common.saved'));
                router.back();
              },
            })
          }
        />
      ) : me.isError ? (
        <View style={{ gap: theme.space.md }}>
          <AppText color="secondary">{t(errorMessageKey(me.error))}</AppText>
          <Button title={t('common.retry')} variant="secondary" onPress={() => void me.refetch()} />
        </View>
      ) : (
        <ActivityIndicator color={theme.color.text.secondary} />
      )}
    </ScrollView>
  );
}

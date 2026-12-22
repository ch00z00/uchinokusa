import { router } from 'expo-router';
import { useTranslation } from 'react-i18next';
import { ScrollView } from 'react-native';

import { useToast } from '@/components/Toast';
import { HouseholdForm } from '@/features/household/HouseholdForm';
import { useManagedHousehold } from '@/features/household/useManagedHousehold';
import { useUpdateHousehold, type Household } from '@/features/household/useHouseholds';
import { useTheme } from '@/theme';

// HH-01 の世帯名と地域の変更（オーナーだけ。要件2-5）。世帯の管理のヘッダーの「編集」（19.4）と、今日の地域の案内から開くモーダル。
// どのタブからも開けるよう、タブの外に置く。保存して閉じると、開いたタブ（ホームか設定）に戻る（weather-advice 7.1）
export default function EditHouseholdScreen() {
  const household = useManagedHousehold();
  if (!household) return null;
  return <EditHousehold household={household} />;
}

function EditHousehold({ household }: { household: Household }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const toast = useToast();
  const update = useUpdateHousehold(household.id);
  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      keyboardShouldPersistTaps="handled"
      keyboardDismissMode="interactive"
      contentContainerStyle={{ padding: theme.space.lg }}
    >
      <HouseholdForm
        initial={{
          name: household.name,
          regionPrefecture: household.regionPrefecture ?? '',
          regionCity: household.regionCity ?? '',
        }}
        submitLabel={t('common.save')}
        pending={update.isPending}
        error={update.error}
        // 地域は空文字を送ると未設定に戻る。保存したらトーストで知らせて閉じる
        onSubmit={(value) =>
          update.mutate(value, {
            onSuccess: () => {
              toast.show(t('common.saved'));
              router.back();
            },
          })
        }
      />
    </ScrollView>
  );
}

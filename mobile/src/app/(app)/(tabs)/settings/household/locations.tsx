import { router } from 'expo-router';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { ListRow } from '@/components/ListRow';
import { can } from '@/features/household/permissions';
import { useManagedHousehold } from '@/features/household/useManagedHousehold';
import type { Household } from '@/features/household/useHouseholds';
import { locationSummaryKeys } from '@/features/location/locationValidation';
import { openNewLocation } from '@/features/location/newLocationFlow';
import { useLocations } from '@/features/location/useLocations';
import { useTheme } from '@/theme';

// LOC-01 置き場所の一覧（要件7）。世帯の設定（HH-01）から開く
export default function LocationsScreen() {
  // 設定で管理している世帯（表示中の世帯とは限らない。19.4）
  const household = useManagedHousehold();
  if (!household) return null;
  return <Locations household={household} />;
}

function Locations({ household }: { household: Household }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const locations = useLocations(household.id);
  // 作成・編集・削除は編集者以上（要件4-3、4-4）。閲覧者には一覧を見せるだけ
  const canEdit = can(household.role, 'edit');

  let list;
  if (locations.data) {
    list =
      locations.data.length === 0 ? (
        <AppText color="secondary" style={{ paddingHorizontal: theme.space.lg }}>
          {t(canEdit ? 'location.list.emptyEditor' : 'location.list.empty')}
        </AppText>
      ) : (
        // 置き場所も、ものを並べる一覧なので、1件ずつのカード（19.4）
        <View style={{ gap: theme.space.sm }}>
          {locations.data.map((location) => (
            <ListRow
              key={location.id}
              card
              title={location.name}
              subtitle={locationSummaryKeys(location)
                .map((key) => t(key))
                .join(t('location.list.separator'))}
              detail={t('location.list.plantCount', { n: location.plantCount })}
              navigates={canEdit}
              onPress={
                canEdit
                  ? () =>
                      router.push({
                        pathname: '/locations/[id]',
                        params: { id: location.id, householdId: household.id },
                      })
                  : undefined
              }
            />
          ))}
        </View>
      );
  } else if (locations.isError) {
    list = (
      <View style={{ paddingHorizontal: theme.space.lg, gap: theme.space.md }}>
        <AppText color="secondary">{t(errorMessageKey(locations.error))}</AppText>
        <Button title={t('common.retry')} variant="secondary" onPress={() => void locations.refetch()} />
      </View>
    );
  } else {
    list = <ActivityIndicator color={theme.color.text.secondary} />;
  }

  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ paddingVertical: theme.space.lg, gap: theme.space.xl }}
    >
      {list}
      <AppText variant="footnote" color="secondary" style={{ paddingHorizontal: theme.space.lg }}>
        {t('location.list.note')}
      </AppText>
      {/* 追加は一覧のいちばん下（19.4。2026-11-28 にユーザーが決定） */}
      {canEdit && (
        <View style={{ paddingHorizontal: theme.space.lg }}>
          <Button title={t('location.list.add')} onPress={() => openNewLocation({ householdId: household.id })} />
        </View>
      )}
    </ScrollView>
  );
}

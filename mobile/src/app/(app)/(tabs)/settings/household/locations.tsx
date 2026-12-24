import { router, Stack } from 'expo-router';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Badge } from '@/components/Badge';
import { Button } from '@/components/Button';
import { headerRightIconButtons } from '@/components/HeaderIconButton';
import { IconButton } from '@/components/IconButton';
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
            // 株数はバッジで見せ、右端に編集のボタンを置く。行そのものは押せなくする
            // （「›」だと、その置き場所の植物の一覧が開くと思われる。2026-12-23 にユーザーが指示）
            <ListRow
              key={location.id}
              card
              title={location.name}
              subtitle={locationSummaryKeys(location)
                .map((key) => t(key))
                .join(t('location.list.separator'))}
              trailing={
                <View style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.sm }}>
                  <View style={{ alignSelf: 'center' }}>
                    <Badge label={t('location.list.plantCount', { n: location.plantCount })} />
                  </View>
                  {canEdit && (
                    <IconButton
                      label={t('location.list.edit', { name: location.name })}
                      symbol={{ ios: 'square.and.pencil', android: 'edit_square' }}
                      onPress={() =>
                        router.push({
                          pathname: '/locations/[id]',
                          params: { id: location.id, householdId: household.id },
                        })
                      }
                    />
                  )}
                </View>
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
      {/* 右上に「ⓘ」（置き場所でできることの説明）と「＋」（追加）を置く。
          追加はフォームの保存のボタンに見えないように、一覧の下から右上に移した（2026-12-23 にユーザーが指示） */}
      <Stack.Screen
        options={headerRightIconButtons([
          {
            label: t('location.help.open'),
            symbol: { ios: 'info.circle', android: 'info' },
            onPress: () => router.push('/locations/help'),
            tintColor: theme.color.accent.default,
            prominent: false,
          },
          ...(canEdit
            ? [
                {
                  label: t('location.list.add'),
                  symbol: { ios: 'plus', android: 'add' },
                  onPress: () => openNewLocation({ householdId: household.id }),
                  tintColor: theme.color.accent.default,
                },
              ]
            : []),
        ])}
      />
      {list}
    </ScrollView>
  );
}

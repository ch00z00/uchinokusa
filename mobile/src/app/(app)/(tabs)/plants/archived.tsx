import { useTranslation } from 'react-i18next';
import { ActivityIndicator, FlatList, useWindowDimensions, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { InfoNote } from '@/components/InfoNote';
import { useSelectedHousehold } from '@/features/household/SelectedHouseholdProvider';
import { useLocations } from '@/features/location/useLocations';
import { padGrid, plantGridCellWidth, plantGridColumns } from '@/features/plant/plantGrid';
import { PlantListItem } from '@/features/plant/PlantListItem';
import { useArchivedPlants } from '@/features/plant/usePlants';
import { useTheme } from '@/theme';

// PLANT-05 アーカイブした植物（要件5-8）。植物の一覧のいちばん下から開く。
// 開くと詳細（PLANT-10）で記録とメモを見られ、編集者以上はそこでアーカイブを解除できる
export default function ArchivedPlantsScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const { width: screenWidth } = useWindowDimensions();
  const cellWidth = plantGridCellWidth(screenWidth, theme.space.lg, theme.space.sm);
  const { state } = useSelectedHousehold();
  const householdId = state.status === 'selected' ? state.household.id : '';
  const plants = useArchivedPlants(householdId);
  const locations = useLocations(householdId);
  const locationNames = new Map(locations.data?.map((l) => [l.id, l.name]));

  let empty;
  if (plants.isError) {
    empty = (
      <View style={{ gap: theme.space.md }}>
        <AppText color="secondary">{t(errorMessageKey(plants.error))}</AppText>
        <Button title={t('common.retry')} variant="secondary" onPress={() => void plants.refetch()} />
      </View>
    );
  } else if (!plants.data) {
    empty = <ActivityIndicator color={theme.color.text.secondary} />;
  } else {
    empty = <AppText color="secondary">{t('plants.archived.empty')}</AppText>;
  }

  return (
    <FlatList
      contentInsetAdjustmentBehavior="automatic"
      // 植物の一覧（PLANT-01）と同じく、正方形のカードの2列のグリッド（19.4）
      data={padGrid(plants.data ?? [], plantGridColumns)}
      numColumns={plantGridColumns}
      keyExtractor={(plant, index) => plant?.id ?? `empty-${index}`}
      columnWrapperStyle={{ gap: theme.space.sm, paddingHorizontal: theme.space.lg }}
      contentContainerStyle={{ gap: theme.space.sm, paddingBottom: theme.space.lg }}
      renderItem={({ item }) => (
        // どのマスも同じ幅にする（plantGridCellWidth）。空きは何も出さない
        <View style={{ width: cellWidth }}>
          {item && (
            <PlantListItem
              plant={item}
              locationName={item.locationId ? locationNames.get(item.locationId) : undefined}
              archived
            />
          )}
        </View>
      )}
      ListHeaderComponent={
        plants.data && plants.data.length > 0 ? (
          <InfoNote style={{ padding: theme.space.lg }}>{t('plants.archived.lead')}</InfoNote>
        ) : undefined
      }
      ListEmptyComponent={<View style={{ padding: theme.space.lg }}>{empty}</View>}
    />
  );
}

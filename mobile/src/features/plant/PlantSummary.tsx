import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import { AppText } from '@/components/AppText';
import { formatDayWithYear } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import type { Plant } from './plantList';

type Props = {
  plant: Plant;
  /** 置き場所名。未設定、または一覧にない（削除された）ときは undefined */
  locationName: string | undefined;
};

/**
 * 植物の詳細（PLANT-10）のタブの上に置く、植物のまとめ（foundations.md の 5章の PlantSummary。19.4）。
 * 左に植物のアバター（写真がない MVP の代わりに、葉のアイコンの円）、右に名前と、種類・置き場所・お迎え日
 */
export function PlantSummary({ plant, locationName }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const species = plant.speciesName ?? plant.speciesFreeText ?? t('plantDetail.unset');
  const size = theme.size.icon.xl + theme.space.lg;
  return (
    <View
      style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.md, paddingHorizontal: theme.space.lg }}
    >
      <View
        style={{
          width: size,
          height: size,
          borderRadius: theme.radius.full,
          backgroundColor: theme.color.accent.subtle,
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <SymbolView
          name={{ ios: 'leaf', android: 'potted_plant' }}
          size={theme.size.icon.lg}
          tintColor={theme.color.accent.default}
          style={{ width: theme.size.icon.lg, height: theme.size.icon.lg }}
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        />
      </View>
      <View style={{ flex: 1, gap: theme.space.xs }}>
        <AppText variant="title3" numberOfLines={2}>
          {plant.name}
        </AppText>
        <AppText variant="subheadline" color="secondary" numberOfLines={1}>
          {t('plantDetail.summary.species', { species })}
        </AppText>
        <AppText variant="subheadline" color="secondary" numberOfLines={1}>
          {t('plantDetail.summary.location', { location: locationName ?? t('plants.list.locationUnset') })}
        </AppText>
        <AppText variant="subheadline" color="secondary" numberOfLines={1}>
          {t('plantDetail.summary.acquiredOn', {
            date: plant.acquiredOn ? formatDayWithYear(plant.acquiredOn) : t('plantDetail.unset'),
          })}
        </AppText>
      </View>
    </View>
  );
}

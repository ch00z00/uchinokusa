import { router } from 'expo-router';
import { useTranslation } from 'react-i18next';
import { Pressable, StyleSheet, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { formatDate, formatDay } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import type { Plant } from './plantList';

type Props = {
  plant: Plant;
  /** 置き場所名。未設定、または一覧にない（削除された）ときは undefined */
  locationName: string | undefined;
  /** アーカイブした植物の一覧（PLANT-05）なら true。予定日の代わりにアーカイブした日を出す */
  archived?: boolean;
};

/**
 * 植物の一覧の項目（foundations.md の 5章の PlantListItem）。正方形の角丸のカードで、2列のグリッドに並べる（19.4）。
 * 押すと植物の詳細（PLANT-10）。次の予定日の作業の種類は、API に足されてから出す（HANDOFF-mobile.md のバックエンドへの依頼3）
 */
export function PlantListItem({ plant, locationName, archived }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const species = plant.speciesName ?? plant.speciesFreeText;
  const place = [locationName ?? t('plants.list.locationUnset'), species]
    .filter(Boolean)
    .join(t('plants.list.separator'));
  const bottom = archived
    ? plant.archivedAt && t('plants.archived.archivedOn', { date: formatDate(plant.archivedAt) })
    : plant.nextDueOn
      ? t('plants.list.next', { date: formatDay(plant.nextDueOn) })
      : t('plants.list.noTask');
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[plant.name, place, bottom].filter(Boolean).join('、')}
      onPress={() => router.push({ pathname: '/plants/[id]', params: { id: plant.id } })}
      style={({ pressed }) => [
        styles.card,
        {
          padding: theme.space.md,
          borderRadius: theme.radius.lg,
          borderWidth: theme.borderWidth.hairline,
          borderColor: theme.color.border.subtle,
          backgroundColor: pressed ? theme.color.bg.subtle : theme.color.bg.surface,
        },
      ]}
    >
      <View style={{ gap: theme.space.xs }}>
        <AppText variant="headline" numberOfLines={2}>
          {plant.name}
        </AppText>
        <AppText variant="footnote" color="secondary" numberOfLines={2}>
          {place}
        </AppText>
      </View>
      <AppText variant="subheadline" color={archived || plant.nextDueOn ? 'primary' : 'secondary'} numberOfLines={2}>
        {bottom}
      </AppText>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  // 正方形にし、上に名前と置き場所、いちばん下に予定日を置く
  card: { flex: 1, aspectRatio: 1, justifyContent: 'space-between' },
});

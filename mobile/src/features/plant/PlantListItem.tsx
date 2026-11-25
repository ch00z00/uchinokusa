import { router } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Pressable, StyleSheet, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { CareKindIcon } from '@/components/CareKindIcon';
import { normalizeCareKind, type CareKind } from '@/features/task/careTask';
import { taskTitle } from '@/features/task/taskText';
import { formatDate, formatDay } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import type { Plant } from './plantList';

type Props = {
  plant: Plant;
  /** 置き場所名。未設定、または一覧にない（削除された）ときは undefined */
  locationName: string | undefined;
  /** アーカイブした植物の一覧（PLANT-05）なら true。予定の代わりにアーカイブした日を出す */
  archived?: boolean;
};

/**
 * 次の予定の作業。API に作業の種類が足されたら（HANDOFF-mobile.md のバックエンドへの依頼3）、`Plant` の
 * `nextDueKind`・`nextDueCustomName` から作る。それまでは日付だけ
 */
function nextCare(plant: Plant): { kind?: CareKind; customName?: string; date: string } | undefined {
  if (!plant.nextDueOn) return undefined;
  const extra = plant as Plant & { nextDueKind?: string; nextDueCustomName?: string };
  return {
    kind: extra.nextDueKind ? normalizeCareKind(extra.nextDueKind) : undefined,
    customName: extra.nextDueCustomName,
    date: plant.nextDueOn,
  };
}

/**
 * 植物の一覧の項目（foundations.md の 5章の PlantListItem）。正方形の角丸のカードで、2列のグリッドに並べる（19.4）。
 * 上に名前と置き場所、真ん中に植物のアイコン、下に次の予定（作業のアイコン・作業の名前・日付）と、詳細へ進む矢印。
 * カード全体を押すと植物の詳細（PLANT-10）。矢印は、押せることを伝えるための印
 */
export function PlantListItem({ plant, locationName, archived }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const species = plant.speciesName ?? plant.speciesFreeText;
  const place = [locationName ?? t('plants.list.locationUnset'), species]
    .filter(Boolean)
    .join(t('plants.list.separator'));
  const next = archived ? undefined : nextCare(plant);

  // いちばん下の2行：作業（アイコンと名前）と日付。アーカイブ済み・予定なしは1行
  let bottom: ReactNode;
  let bottomLabel: string;
  if (archived) {
    bottomLabel = plant.archivedAt ? t('plants.archived.archivedOn', { date: formatDate(plant.archivedAt) }) : '';
    bottom = (
      <AppText variant="footnote" color="secondary" numberOfLines={2}>
        {bottomLabel}
      </AppText>
    );
  } else if (!next) {
    bottomLabel = t('plants.list.noTask');
    bottom = (
      <AppText variant="subheadline" color="secondary">
        {bottomLabel}
      </AppText>
    );
  } else {
    const title = next.kind
      ? taskTitle({ kind: next.kind, customName: next.customName }, t)
      : t('plants.list.nextCare');
    bottomLabel = `${title}、${formatDay(next.date)}`;
    bottom = (
      <View style={{ gap: theme.space.xs }}>
        <View style={[styles.row, { gap: theme.space.xs }]}>
          {next.kind && <CareKindIcon kind={next.kind} size="sm" />}
          <AppText
            variant="subheadline"
            numberOfLines={1}
            style={[
              styles.shrink,
              next.kind ? { color: theme.color.care[next.kind] } : { color: theme.color.text.secondary },
            ]}
          >
            {title}
          </AppText>
        </View>
        <AppText variant="footnote" numberOfLines={1}>
          {formatDay(next.date)}
        </AppText>
      </View>
    );
  }

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[plant.name, place, bottomLabel].filter(Boolean).join('、')}
      accessibilityHint={t('plants.list.openHint')}
      onPress={() => router.push({ pathname: '/plants/[id]', params: { id: plant.id } })}
      style={({ pressed }) => [
        styles.card,
        {
          padding: theme.space.md,
          gap: theme.space.sm,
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
        <AppText variant="footnote" color="secondary" numberOfLines={1}>
          {place}
        </AppText>
      </View>
      {/* 写真がない（MVP）ので、植物のアイコンを置く */}
      <View style={styles.center}>
        <SymbolView
          name={{ ios: 'leaf', android: 'potted_plant' }}
          size={theme.size.icon.xl}
          tintColor={theme.color.text.tertiary}
          style={{ width: theme.size.icon.xl, height: theme.size.icon.xl }}
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        />
      </View>
      <View style={[styles.row, { gap: theme.space.sm }]}>
        <View style={styles.shrink}>{bottom}</View>
        {/* 詳細へ進めることを伝える矢印（カード全体が押せる） */}
        <View
          style={[
            styles.arrow,
            {
              width: theme.size.icon.lg,
              height: theme.size.icon.lg,
              borderRadius: theme.radius.full,
              backgroundColor: theme.color.accent.subtle,
            },
          ]}
        >
          <SymbolView
            name={{ ios: 'chevron.right', android: 'chevron_right' }}
            size={theme.size.icon.sm}
            tintColor={theme.color.accent.default}
            style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
          />
        </View>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: { flex: 1, aspectRatio: 1 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  row: { flexDirection: 'row', alignItems: 'center' },
  shrink: { flex: 1, flexShrink: 1 },
  arrow: { alignItems: 'center', justifyContent: 'center', alignSelf: 'flex-end' },
});

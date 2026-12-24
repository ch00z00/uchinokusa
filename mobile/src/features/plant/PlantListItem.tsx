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

/** 次の予定の作業（`nextDueOn` と同じタスクの作業の種類と作業名。バックエンドへの依頼3で足された） */
function nextCare(plant: Plant): { kind?: CareKind; customName?: string; date: string } | undefined {
  if (!plant.nextDueOn) return undefined;
  return {
    kind: plant.nextDueKind ? normalizeCareKind(plant.nextDueKind) : undefined,
    customName: plant.nextDueCustomName,
    date: plant.nextDueOn,
  };
}

/** 円の中にアイコンを置く（植物・矢印・次の作業）。地の色と円の直径を選ぶ */
function Circle({ size, background, children }: { size: number; background: string; children: ReactNode }) {
  const theme = useTheme();
  return (
    <View
      style={[
        styles.circle,
        { width: size, height: size, borderRadius: theme.radius.full, backgroundColor: background },
      ]}
    >
      {children}
    </View>
  );
}

/**
 * 植物の一覧の項目（foundations.md の 5章の PlantListItem）。正方形の角丸のカードで、2列のグリッドに並べる（19.4）。
 * - 上の段：植物のアイコン。右端の上下の中央に、詳細へ進む小さな矢印（カード全体が押せることを伝える印）
 * - その下：植物名と置き場所・種類
 * - 左下：次のお手入れ。作業のアイコンの右に、作業の名前（作業の種類の色）と日付を縦に並べ、アイコンの高さに収める
 */
export function PlantListItem({ plant, locationName, archived }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const species = plant.speciesName ?? plant.speciesFreeText;
  const place = [locationName ?? t('plants.list.locationUnset'), species]
    .filter(Boolean)
    .join(t('plants.list.separator'));
  const next = archived ? undefined : nextCare(plant);
  // 次のお手入れのアイコンの円（2行の文字がこの高さに収まる）
  const nextSize = theme.size.icon.xl;

  let bottom: ReactNode;
  let bottomLabel: string;
  if (archived || !next) {
    bottomLabel = archived
      ? plant.archivedAt
        ? t('plants.archived.archivedOn', { date: formatDate(plant.archivedAt) })
        : ''
      : t('plants.list.noTask');
    bottom = (
      <AppText variant="footnote" color="secondary" numberOfLines={2}>
        {bottomLabel}
      </AppText>
    );
  } else {
    const title = next.kind
      ? taskTitle({ kind: next.kind, customName: next.customName }, t)
      : t('plants.list.nextCare');
    bottomLabel = `${title}、${formatDay(next.date)}`;
    bottom = (
      <View style={[styles.row, { gap: theme.space.sm }]}>
        {/* 地を作業の種類の色にし、アイコンは白抜き（カレンダーの完了の印とそろえる） */}
        <Circle size={nextSize} background={next.kind ? theme.color.care[next.kind] : theme.color.bg.subtle}>
          {next.kind ? (
            <CareKindIcon kind={next.kind} size="md" color={theme.color.bg.surface} />
          ) : (
            // 作業の種類がない（古いサーバー）ときは、カレンダーのアイコン
            <SymbolView
              name={{ ios: 'calendar', android: 'calendar_month' }}
              size={theme.size.icon.md}
              tintColor={theme.color.text.secondary}
              style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
            />
          )}
        </Circle>
        <View style={[styles.shrink, { height: nextSize, justifyContent: 'center' }]}>
          <AppText
            variant="footnote"
            numberOfLines={1}
            style={{
              fontWeight: theme.text.headline.fontWeight,
              color: next.kind ? theme.color.care[next.kind] : theme.color.text.secondary,
            }}
          >
            {title}
          </AppText>
          <AppText variant="footnote" numberOfLines={1}>
            {formatDay(next.date)}
          </AppText>
        </View>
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
          // 右端の矢印と文字が重ならないように、右の内側を広げる
          paddingRight: theme.space.md + theme.size.icon.sm,
          gap: theme.space.sm,
          borderRadius: theme.radius.lg,
          borderWidth: theme.borderWidth.hairline,
          borderColor: theme.color.border.subtle,
          backgroundColor: pressed ? theme.color.bg.subtle : theme.color.bg.surface,
        },
      ]}
    >
      <View style={styles.row}>
        {/* 植物のアイコン（写真がない MVP の代わり）。icon/xl + space/lg（56pt。2026-12-24 にユーザーが「もう少し大きく」と指示） */}
        <Circle size={theme.size.icon.xl + theme.space.lg} background={theme.color.bg.subtle}>
          <SymbolView
            name={{ ios: 'leaf', android: 'potted_plant' }}
            size={theme.size.icon.lg}
            tintColor={theme.color.text.secondary}
            style={{ width: theme.size.icon.lg, height: theme.size.icon.lg }}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
          />
        </Circle>
      </View>
      <View style={[styles.grow, { gap: theme.space.xs }]}>
        <AppText variant="headline" numberOfLines={1}>
          {plant.name}
        </AppText>
        <AppText variant="footnote" color="secondary" numberOfLines={1}>
          {place}
        </AppText>
      </View>
      {bottom}
      {/* 詳細へ進めることを伝える矢印。カードの右端の上下の中央に、背景なしで小さく置く（カード全体が押せる） */}
      <View pointerEvents="none" style={[styles.arrow, { right: theme.space.sm }]}>
        <SymbolView
          name={{ ios: 'chevron.right', android: 'chevron_right' }}
          size={theme.size.icon.sm}
          tintColor={theme.color.accent.default}
          style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        />
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  card: { width: '100%', aspectRatio: 1 },
  row: { flexDirection: 'row', alignItems: 'center' },
  arrow: { position: 'absolute', top: 0, bottom: 0, justifyContent: 'center' },
  grow: { flex: 1 },
  shrink: { flex: 1, flexShrink: 1 },
  circle: { alignItems: 'center', justifyContent: 'center' },
});

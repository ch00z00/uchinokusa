import { Fragment, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import { AppText } from '@/components/AppText';
import { Divider } from '@/components/Divider';
import { IconCircle } from '@/components/IconCircle';
import { formatYearMonthDay } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import type { Plant } from './plantList';

type Props = {
  plant: Plant;
  /** 置き場所名。未設定、または一覧にない（削除された）ときは undefined */
  locationName: string | undefined;
};

/**
 * 植物の詳細（PLANT-10）のタブの上に置く、植物のまとめ（foundations.md の 5章の PlantSummary。19.4）。
 * 左に植物のアバター（写真がない MVP の代わりに、葉のアイコンの円）、右に名前と、種類・置き場所・お迎え日の表
 * （項目名を左、値を右端にそろえ、間に線）。
 * アバターの直径は、右の植物の情報の高さに合わせる。ただし 96pt を上限にする。
 * アバターと情報の間は space/lg。全体を bg/subtle の基本情報カードに入れる（どちらも 2026-12-23 にユーザーが指示）
 */
// アバターの大きさの上限。情報に合わせて大きくなりすぎると、右の情報の幅が狭まり、値が「…」で切れるため（2026-12-23 にユーザーが指示）
const MAX_AVATAR = 96;

export function PlantSummary({ plant, locationName }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  // 右の情報の高さ。測れるまでは、今までの大きさ（lg）で出す
  const [infoHeight, setInfoHeight] = useState<number>();
  const species = plant.speciesName ?? plant.speciesFreeText ?? t('plantDetail.unset');
  const details = [
    { label: t('plantDetail.summary.species'), value: species },
    { label: t('plantDetail.summary.location'), value: locationName ?? t('plants.list.locationUnset') },
    {
      label: t('plantDetail.summary.acquiredOn'),
      value: plant.acquiredOn ? formatYearMonthDay(plant.acquiredOn) : t('plantDetail.unset'),
    },
  ];
  return (
    <View
      style={{
        flexDirection: 'row',
        // アバターは上下の中央（上端そろえも試したが、中央に戻した。2026-12-24 にユーザーが指示）
        alignItems: 'center',
        gap: theme.space.lg,
        marginHorizontal: theme.space.lg,
        // 基本情報のカード。背景は bg/subtle（薄いグレー寄りの色）で、白いお手入れのカードと分ける。
        // 下のセグメントとの間は、画面の間隔（xl）に sm を足して 2xl にする（2026-12-23 にユーザーが指示）
        marginBottom: theme.space.sm,
        padding: theme.space.md,
        borderRadius: theme.radius.lg,
        backgroundColor: theme.color.bg.subtle,
      }}
    >
      <IconCircle
        symbol={{ ios: 'leaf', android: 'potted_plant' }}
        size="lg"
        diameter={infoHeight === undefined ? undefined : Math.min(infoHeight, MAX_AVATAR)}
      />
      <View
        style={{ flex: 1, gap: theme.space.xs }}
        onLayout={(e) => setInfoHeight(Math.round(e.nativeEvent.layout.height))}
      >
        <AppText variant="title2" numberOfLines={2}>
          {plant.name}
        </AppText>
        {/* 詳しい情報は、項目名を左に、値を右端にそろえ、項目の間を線で分ける（2026-12-23 にユーザーが指示） */}
        <View>
          {details.map((detail, index) => (
            <Fragment key={detail.label}>
              {index > 0 && <Divider />}
              <View
                accessible
                accessibilityLabel={`${detail.label}、${detail.value}`}
                style={{
                  flexDirection: 'row',
                  justifyContent: 'space-between',
                  alignItems: 'center',
                  gap: theme.space.sm,
                  paddingVertical: theme.space.xs,
                }}
              >
                <AppText variant="subheadline" color="secondary">
                  {detail.label}
                </AppText>
                <AppText variant="subheadline" numberOfLines={1} style={{ flexShrink: 1, textAlign: 'right' }}>
                  {detail.value}
                </AppText>
              </View>
            </Fragment>
          ))}
        </View>
      </View>
    </View>
  );
}

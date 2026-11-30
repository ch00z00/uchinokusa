import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import type { CareKind } from '@/features/task/careTask';
import { daysBetween, formatDay } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { CareKindCircle } from './CareKindCircle';

type Props = {
  kind: CareKind;
  /** 作業の名前（「その他」は作業名） */
  title: string;
  /** 最後にした日（YYYY-MM-DD） */
  performedOn: string;
  /** 今日（YYYY-MM-DD）。「○日前」を数える */
  today: string;
};

/**
 * 作業の種類ごとの最後にした日（アプリの層。foundations.md の 5章の LastPerformedCard。PLANT-11、要件12-3。19.3）。
 * 履歴の上に横に並べる小さなカード。一覧の行と形を変え、同じ内容の繰り返しに見えないようにする。
 * 「○日前」で、周期の違う作業（水やりは数日おき、植え替えは年に1回）の間隔をつかめるようにする
 */
export function LastPerformedCard({ kind, title, performedOn, today }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const days = daysBetween(performedOn, today);
  const ago = days <= 0 ? t('history.ago.today') : t('history.ago.days', { count: days });
  return (
    <View
      accessible
      accessibilityLabel={`${title}、${formatDay(performedOn)}、${ago}`}
      style={{
        gap: theme.space.xs,
        padding: theme.space.md,
        borderRadius: theme.radius.lg,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
        backgroundColor: theme.color.bg.surface,
      }}
    >
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.sm }}>
        <CareKindCircle kind={kind} size="sm" />
        <AppText variant="subheadline">{title}</AppText>
      </View>
      <AppText variant="headline">{formatDay(performedOn)}</AppText>
      <AppText variant="footnote" color="secondary">
        {ago}
      </AppText>
    </View>
  );
}

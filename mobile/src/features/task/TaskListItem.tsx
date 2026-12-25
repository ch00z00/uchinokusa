import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { StyleSheet, View } from 'react-native';

import { Badge } from '@/components/Badge';
import { CareKindCircle } from '@/components/CareKindCircle';
import { AppText } from '@/components/AppText';
import { ListRow } from '@/components/ListRow';
import { OverdueBadge } from '@/components/OverdueBadge';
import { formatDay } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import { currentInterval, type CareTask } from './careTask';
import { formatInterval, taskTitle } from './taskText';

type Props = {
  task: CareTask;
  /** 植え替えの時期の注意（16.3c）。あれば、いちばん下に「注意：」の行を出す */
  caution?: string;
  /** 押すとタスクの編集（16.3b。編集者以上）。渡さなければ押せない */
  onPress?: () => void;
  /** 次の予定日を過ぎた日数（17.4）。1以上なら「3日過ぎています」を出し、行ごと目立たせる */
  overdueDays?: number;
};

/**
 * 植物の詳細のタスク（foundations.md の 5章の TaskListItem。PLANT-10、要件8-2）。
 * 左に作業の種類のアイコン、題名に作業の名前、補足に周期（季節ごとの周期なら「今：夏 4日ごと」）・次の予定日・実行条件。
 * 行は ListCard の中に並べ、行の間を線で分ける（2026-12-25 にユーザーが指示。それまでは1件ずつのカード）。
 * 一時停止中ならバッジを出す。植え替えの予定日が向かない時期なら、注意の行を出す
 */
export function TaskListItem({ task, caution, onPress, overdueDays = 0 }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const { interval, season } = currentInterval(task, new Date());
  const intervalText = formatInterval(interval, t);
  const paused = task.status === 'paused';
  const summary = [
    season ? t('tasks.list.seasonalNow', { season: t(`care.season.${season}`), interval: intervalText }) : intervalText,
    // 一時停止中は予定・今日やることに出ないので、次の予定日を出さない
    !paused && task.nextDueOn ? t('tasks.list.next', { date: formatDay(task.nextDueOn) }) : undefined,
  ]
    .filter(Boolean)
    .join(t('tasks.list.separator'));
  return (
    <ListRow
      leading={<CareKindCircle kind={task.kind} />}
      title={taskTitle(task, t)}
      accessory={
        paused ? (
          <Badge label={t('tasks.list.paused')} />
        ) : overdueDays > 0 ? (
          <OverdueBadge days={overdueDays} onTint />
        ) : undefined
      }
      emphasized={overdueDays > 0}
      subtitle={task.conditionText ? `${summary}\n${task.conditionText}` : summary}
      footer={
        caution ? (
          // 気づけるように、警告のシンボル（color/accent）と本文の色の文字で出す。色だけに頼らず「注意：」の言葉でも示す
          <View style={[styles.caution, { gap: theme.space.xs }]}>
            <SymbolView
              name={{ ios: 'exclamationmark.triangle.fill', android: 'warning' }}
              size={theme.size.icon.sm}
              tintColor={theme.color.accent.default}
              style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
              accessibilityElementsHidden
              importantForAccessibility="no-hide-descendants"
            />
            <AppText variant="footnote" style={styles.cautionText}>
              {t('suggestion.repottingAvoid.listNote', { message: caution })}
            </AppText>
          </View>
        ) : undefined
      }
      navigates={onPress !== undefined}
      onPress={onPress}
    />
  );
}

const styles = StyleSheet.create({
  caution: { flexDirection: 'row', alignItems: 'flex-start' },
  cautionText: { flexShrink: 1 },
});

import { SegmentedControl } from '@expo/ui/community/segmented-control';
import { Fragment } from 'react';
import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import { seasons, type Season } from '@/features/task/careTask';
import type { IntervalForm, TaskFormInput } from '@/features/task/taskValidation';
import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { FieldLabel } from './FieldLabel';
import { IntervalInput } from './IntervalInput';
import { Divider } from './Divider';

type Props = {
  /** 年間共通の周期 */
  interval: IntervalForm;
  onIntervalChange: (interval: IntervalForm) => void;
  intervalError: string | null;
  /** 季節ごとの周期。`enabled` が「季節ごと」を選んでいるか */
  value: TaskFormInput['seasonal'];
  onChange: (value: TaskFormInput['seasonal']) => void;
  /** 季節ごとの入力の誤り */
  errorOf: (season: Season) => string | null;
};

const modes = ['annual', 'seasonal'] as const;

/**
 * 周期の欄（foundations.md の 5章の SeasonalIntervalEditor。要件8-6）。
 * 見出し「周期」（ほかの欄の名前と同じ見た目）の下に、OS のセグメント「年間共通／季節ごと」、選んだ形の説明（アイコンなしの footnote）、
 * 周期の入力を並べ、ひとまとまりにする。季節ごとのときは、春・夏・秋・冬の入力を薄い線で区切る。
 * はじめは「季節ごとに変える」のスイッチだったが、周期との関係と、2つの形から選ぶ操作であることが伝わりにくかった
 * （2026-12-23 にユーザーが指示。セグメントの名前はユーザーテストで確かめるまで、この言葉のままにする）
 */
export function SeasonalIntervalEditor({ interval, onIntervalChange, intervalError, value, onChange, errorOf }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const mode = value.enabled ? 'seasonal' : 'annual';
  const set = (season: Season, next: IntervalForm) => onChange({ ...value, [season]: next });
  return (
    <View style={{ gap: theme.space.sm }}>
      {/* 見出しは、ほかの欄の名前（FormField）とそろえる（2026-12-23 にユーザーが指示） */}
      <FieldLabel accessibilityRole="header">{t('tasks.form.interval')}</FieldLabel>
      <SegmentedControl
        accessibilityLabel={t('tasks.form.intervalMode.label')}
        values={modes.map((m) => t(`tasks.form.intervalMode.${m}`))}
        selectedIndex={modes.indexOf(mode)}
        onChange={(e) => {
          const next = modes[e.nativeEvent.selectedSegmentIndex];
          if (next) onChange({ ...value, enabled: next === 'seasonal' });
        }}
      />
      {/* セグメントの下の説明と入力は、左右を space/md 内側に寄せ、選んだ形の中身としてまとまって見せる
          （周期の項目としてのまとまりが弱かった。2026-12-23 にユーザーが指示） */}
      <View style={{ paddingHorizontal: theme.space.md, gap: theme.space.sm }}>
        <AppText variant="footnote" color="secondary">
          {t(`tasks.form.intervalMode.${mode}Description`)}
        </AppText>
        {/* 説明と入力の間は、ほかより少し広く空ける（gap の space/sm に space/xs を足して space/md） */}
        <View style={{ marginTop: theme.space.xs }}>
          {mode === 'annual' ? (
            // 見出し「周期」がこの入力の名前なので、入力の上の名前は出さない（読み上げには使う）
            <IntervalInput
              label={t('tasks.form.interval')}
              labelHidden
              value={interval}
              onChange={onIntervalChange}
              error={intervalError}
            />
          ) : (
            seasons.map((season, i) => (
              <Fragment key={season}>
                {i > 0 && <Divider style={{ marginVertical: theme.space.md }} />}
                <IntervalInput
                  label={t(`care.seasonMonths.${season}`)}
                  value={value[season]}
                  onChange={(next) => set(season, next)}
                  error={errorOf(season)}
                />
              </Fragment>
            ))
          )}
        </View>
      </View>
    </View>
  );
}

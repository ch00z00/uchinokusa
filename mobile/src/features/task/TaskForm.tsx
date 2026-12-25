import { SegmentedControl } from '@expo/ui/community/segmented-control';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Keyboard, StyleSheet, View } from 'react-native';

import { ApiError } from '@/api';
import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { FieldLabel } from '@/components/FieldLabel';
import { CareKindCircle } from '@/components/CareKindCircle';
import { DateField } from '@/components/DateField';
import { FormField } from '@/components/FormField';
import { SeasonalIntervalEditor } from '@/components/SeasonalIntervalEditor';
import { InfoNote } from '@/components/InfoNote';
import { FormHeader } from '@/components/FormHeader';
import { useTheme } from '@/theme';

import { careKinds, seasons, type CareKind, type CareTaskDefault, type Season } from './careTask';
import {
  changeKind,
  isRecommendedCondition,
  isTaskFormDirty,
  validateTaskForm,
  type TaskField,
  type TaskFieldError,
  type TaskFormInput,
} from './taskValidation';

type Props = {
  initial: TaskFormInput;
  /** 植物マスタのおすすめ（実行条件の初期値。要件6-4） */
  defaults: readonly CareTaskDefault[];
  /** 作成なら true（作業の種類を選べる。作成したあとは変えられない） */
  creating: boolean;
  /** 予定日の欄の見出し（作成は「初回の予定日」） */
  dueLabel: string;
  /** 予定日の欄の下の補足（編集では、周期を変えても予定日は変わらないこと） */
  dueHint?: string;
  /** 選べる最初の予定日（`YYYY-MM-DD`）。作成では今日 */
  minDueOn?: string;
  submitLabel: string;
  onSubmit: (value: TaskFormInput & { kind: CareKind }) => void;
  pending: boolean;
  /** 送信の失敗（422 の入力のエラーは、入力欄の下に出す） */
  error: unknown;
};

/** サーバーの入力のエラーの項目名（`seasonalIntervals.summer` など）を、入力欄にあてはめる */
function serverField(field: string): TaskField | undefined {
  const seasonal = /^seasonalIntervals\.(\w+)$/.exec(field)?.[1];
  if (seasonal) return seasons.includes(seasonal as Season) ? `seasonal.${seasonal as Season}` : undefined;
  const known: TaskField[] = ['kind', 'customName', 'interval', 'nextDueOn', 'conditionText', 'note'];
  return known.includes(field as TaskField) ? (field as TaskField) : undefined;
}

/** お手入れタスクの入力（TASK-01 の作成と編集で使う。要件8-1〜8-6） */
export function TaskForm(props: Props) {
  const { initial, defaults, creating, dueLabel, dueHint, minDueOn, submitLabel, onSubmit, pending, error } = props;
  const { t } = useTranslation();
  const theme = useTheme();
  const [input, setInput] = useState(initial);
  const [inputErrors, setInputErrors] = useState<Partial<Record<TaskField, TaskFieldError>>>({});

  const update = (next: TaskFormInput, fields: TaskField[]) => {
    setInput(next);
    // 入力を直したら、その欄のエラーを消す
    setInputErrors((errors) =>
      Object.fromEntries(Object.entries(errors).filter(([f]) => !fields.includes(f as TaskField))),
    );
  };

  const submit = () => {
    const result = validateTaskForm(input, minDueOn);
    if (!result.ok) {
      setInputErrors(result.errors);
      return;
    }
    setInputErrors({});
    // 送ったら入力欄のフォーカスを外す（キーボードを閉じ、結果を見えるようにする）
    Keyboard.dismiss();
    onSubmit(result.value);
  };

  const serverErrors: Partial<Record<TaskField, string>> = {};
  if (error instanceof ApiError && error.code === 'validation_failed') {
    for (const [field, code] of Object.entries(error.fields)) {
      const key = serverField(field);
      if (key) serverErrors[key] = code;
    }
  }
  const fieldError = (field: TaskField): string | null => {
    const code = inputErrors[field] ?? serverErrors[field];
    if (code === undefined) return null;
    const base = field.startsWith('seasonal.') ? 'interval' : field;
    const key = `tasks.form.errors.${base}.${code}`;
    return t(key, { defaultValue: t('errors.validation_failed') });
  };
  const hasFieldError = Object.keys(inputErrors).length > 0 || Object.keys(serverErrors).length > 0;
  const kind = input.kind;

  return (
    <View style={{ gap: theme.space.lg }}>
      {/* 作業の種類は、フォームの題名として目立たせ、下の欄との間を広めに空ける（space/lg + space/sm = space/xl）。
          平らに並んで見づらかった（2026-12-23 にユーザーが指示） */}
      <View style={{ gap: theme.space.xs, marginBottom: theme.space.sm }}>
        <FieldLabel>{t('tasks.form.kind')}</FieldLabel>
        {creating ? (
          // 作業の種類は OS のセグメントの切り替えで選ぶ。選んだ種類はアイコンと色でも示す
          <SegmentedControl
            accessibilityLabel={t('tasks.form.kind')}
            values={careKinds.map((k) => t(`care.kind.${k}`))}
            selectedIndex={kind === '' ? -1 : careKinds.indexOf(kind)}
            onChange={(e) => {
              const next = careKinds[e.nativeEvent.selectedSegmentIndex];
              if (next) update(changeKind(input, next, defaults), ['kind', 'interval', 'conditionText']);
            }}
          />
        ) : null}
        {kind !== '' && (
          // 一覧のカードと同じ、作業の色で塗った丸のアイコンに、本文の大きさの名前を並べる。丸も文字に合わせて小さい sm にする（2026-12-23 に title2 から試しに改めた）
          <View style={[styles.row, { gap: theme.space.sm, paddingTop: theme.space.xs }]}>
            <CareKindCircle kind={kind} size="sm" />
            <AppText accessibilityRole="header">{t(`care.kind.${kind}`)}</AppText>
          </View>
        )}
        {fieldError('kind') && (
          <AppText variant="footnote" color="danger">
            {fieldError('kind')}
          </AppText>
        )}
      </View>
      {kind === 'other' && (
        <FormField
          label={t('tasks.form.customName')}
          placeholder={t('tasks.form.customNamePlaceholder')}
          value={input.customName}
          onChangeText={(customName) => update({ ...input, customName }, ['customName'])}
          error={fieldError('customName')}
          returnKeyType="done"
        />
      )}
      {/* 周期は、見出し「周期」の下で「年間共通／季節ごと」を選び、選んだ形の周期だけを入れる
          （基本の周期と重ねて入れさせない。2026-11-22）。2026-12-23 にスイッチからセグメントに改めた */}
      <SeasonalIntervalEditor
        interval={input.interval}
        onIntervalChange={(interval) => update({ ...input, interval }, ['interval'])}
        intervalError={fieldError('interval')}
        value={input.seasonal}
        onChange={(seasonal) => {
          // 季節ごとに切り替えたとき、空の季節はそれまでの周期で埋める（変えたい季節だけ直せばよいように）
          const filled =
            seasonal.enabled && !input.seasonal.enabled
              ? {
                  ...seasonal,
                  ...Object.fromEntries(
                    seasons.map((s) => [s, seasonal[s].value === '' ? input.interval : seasonal[s]]),
                  ),
                }
              : seasonal;
          update(
            { ...input, seasonal: filled },
            seasons.map((s) => `seasonal.${s}` as const),
          );
        }}
        errorOf={(season) => fieldError(`seasonal.${season}`)}
      />
      <View style={{ gap: theme.space.xs }}>
        <DateField
          label={dueLabel}
          value={input.nextDueOn}
          onChange={(nextDueOn) => update({ ...input, nextDueOn }, ['nextDueOn'])}
          minimumDate={minDueOn}
          clearable={false}
          error={fieldError('nextDueOn')}
        />
        {dueHint && <InfoNote>{dueHint}</InfoNote>}
      </View>
      <View style={{ gap: theme.space.xs }}>
        <FormField
          label={t('common.optional', { label: t('tasks.form.conditionText') })}
          placeholder={t('tasks.form.conditionPlaceholder')}
          value={input.conditionText}
          onChangeText={(conditionText) => update({ ...input, conditionText }, ['conditionText'])}
          error={fieldError('conditionText')}
          returnKeyType="done"
        />
        {/* 植物マスタのおすすめのままなら、そう示す（要件6-4） */}
        {isRecommendedCondition(input, defaults) && <InfoNote>{t('tasks.form.recommended')}</InfoNote>}
      </View>
      <FormField
        label={t('common.optional', { label: t('tasks.form.note') })}
        placeholder={t('tasks.form.notePlaceholder')}
        value={input.note}
        onChangeText={(note) => update({ ...input, note }, ['note'])}
        error={fieldError('note')}
        multiline
      />
      {error !== null && error !== undefined && !hasFieldError && (
        <AppText variant="footnote" color="danger">
          {t(errorMessageKey(error))}
        </AppText>
      )}
      {/* 保存は、ヘッダーの右の ✓ で行う（左の ✕ で閉じる。2026-12-23 にユーザーが指示） */}
      <FormHeader
        saveLabel={submitLabel}
        onSave={submit}
        saveDisabled={pending}
        dirty={isTaskFormDirty(input, initial)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center' },
});

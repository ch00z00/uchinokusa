import { DateTimePicker } from '@expo/ui/community/datetime-picker';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Platform, StyleSheet, View } from 'react-native';

import { openDatePicker } from '@/lib/datePicker';
import { formatDayWithYear, parseDay, toDayString } from '@/lib/formatDate';
import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { FieldLabel } from './FieldLabel';
import { Button } from './Button';
import { ListRow } from './ListRow';

type Props = {
  label: string;
  /** `YYYY-MM-DD`。空文字は未設定 */
  value: string;
  onChange: (value: string) => void;
  /** 選べる最後の日（`YYYY-MM-DD`）。購入日なら今日 */
  maximumDate?: string;
  /** 選べる最初の日（`YYYY-MM-DD`）。タスクの初回の予定日なら今日 */
  minimumDate?: string;
  /** 入力欄の下に出す理由 */
  error?: string | null;
  /** 「未設定に戻す」を出すか（任意の項目なら true） */
  clearable?: boolean;
};

/**
 * 日付の欄（foundations.md の 5章の DateField）。種類・置き場所の欄（ChoiceField）と同じ行で、日付か「未設定」を出す。
 * 押すと、iOS は OS のシートに OS のカレンダー（/date）を、Android は OS の日付のダイアログを出す。
 * 任意の項目（clearable）なら、未設定から始められ、未設定に戻せる（iOS はシートの中、Android は欄の下のボタン）。
 * 2026-12-22 にユーザーが指示して、compact の DatePicker（灰色の背景の日付）と欄の下の「未設定に戻す」から改めた
 */
export function DateField({ label, value, onChange, maximumDate, minimumDate, error, clearable = true }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  // Android のダイアログを出しているか
  const [dialogOpen, setDialogOpen] = useState(false);

  const ios = Platform.OS === 'ios';
  const open = () =>
    ios ? openDatePicker({ title: label, value, minimumDate, maximumDate, clearable, onChange }) : setDialogOpen(true);
  return (
    <View style={{ gap: theme.space.xs }}>
      <FieldLabel>{label}</FieldLabel>
      <View style={{ borderRadius: theme.radius.md, overflow: 'hidden' }}>
        <ListRow
          title={value === '' ? t('dateField.unset') : formatDayWithYear(value)}
          navigates
          accessibilityHint={t('dateField.hint')}
          onPress={open}
        />
      </View>
      {dialogOpen && (
        <DateTimePicker
          value={value === '' ? new Date() : parseDay(value)}
          mode="date"
          maximumDate={maximumDate ? parseDay(maximumDate) : undefined}
          minimumDate={minimumDate ? parseDay(minimumDate) : undefined}
          accentColor={theme.color.accent.default}
          onValueChange={(_, date) => {
            setDialogOpen(false);
            onChange(toDayString(date));
          }}
          onDismiss={() => setDialogOpen(false)}
        />
      )}
      {!ios && clearable && value !== '' && (
        <View style={styles.clear}>
          <Button title={t('dateField.clear')} variant="secondary" onPress={() => onChange('')} />
        </View>
      )}
      {error && (
        <AppText variant="footnote" color="danger">
          {error}
        </AppText>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  clear: { alignSelf: 'flex-start' },
});

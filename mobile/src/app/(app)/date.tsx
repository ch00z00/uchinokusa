import { DateTimePicker } from '@expo/ui/community/datetime-picker';
import { router, Stack } from 'expo-router';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ScrollView, View } from 'react-native';

import { Button } from '@/components/Button';
import { currentDateRequest, pickDate } from '@/lib/datePicker';
import { parseDay, toDayString } from '@/lib/formatDate';
import { useTheme } from '@/theme';

// 日付のシート（OS のシートに、OS のカレンダー（inline の DatePicker）を置く。foundations.md の 5章の DateField）。
// DateField の行から開く。［決定］で欄に入れ、任意の項目なら［未設定に戻す］で空にする。下に引くと、変えずに閉じる
export default function DateScreen() {
  const { t, i18n } = useTranslation();
  const theme = useTheme();
  // 開いたときの依頼を持つ（決めたあとに依頼が消えても、閉じる途中の表示が変わらないように）
  const [request] = useState(currentDateRequest);
  const [date, setDate] = useState(() => (request ? initialDate(request.value, request.maximumDate) : new Date()));

  // アプリを開き直したあとなどで依頼がなければ、何も変えずに閉じる
  useEffect(() => {
    if (!request) router.back();
  }, [request]);
  if (!request) return null;

  const close = (value: string) => {
    pickDate(value);
    router.back();
  };
  return (
    <>
      {/* シートの地は不透明にする（iOS 26 の標準は透けて、後ろの赤い削除のボタンなどがカレンダーの裏に見えた。2026-12-23 にユーザーが指示） */}
      <Stack.Screen options={{ title: request.title, contentStyle: { backgroundColor: theme.color.bg.base } }} />
      {/* 中身は見出しの下から始める（automatic でないと、カレンダーの枠が見出しの裏から始まり、上が大きく空いた）。
          カレンダーは中に上の余白を持つので、上の余白は付けない。シートの余った高さは下に回る */}
      <ScrollView
        contentInsetAdjustmentBehavior="automatic"
        contentContainerStyle={{
          paddingHorizontal: theme.space.lg,
          paddingBottom: theme.space.lg,
          gap: theme.space.md,
        }}
      >
        <DateTimePicker
          value={date}
          mode="date"
          display="inline"
          // 端末の言語ではなく、アプリの言語で出す（アプリの文言と言語をそろえる）
          locale={i18n.language}
          maximumDate={request.maximumDate ? parseDay(request.maximumDate) : undefined}
          minimumDate={request.minimumDate ? parseDay(request.minimumDate) : undefined}
          accentColor={theme.color.accent.default}
          onValueChange={(_, next) => setDate(next)}
        />
        <View style={{ gap: theme.space.md }}>
          <Button title={t('dateField.done')} onPress={() => close(toDayString(date))} />
          {request.clearable && request.value !== '' && (
            <Button title={t('dateField.clear')} variant="secondary" onPress={() => close('')} />
          )}
        </View>
      </ScrollView>
    </>
  );
}

/** 未設定なら今日（選べる最後の日のほうが前ならその日）から始める */
function initialDate(value: string, maximumDate: string | undefined): Date {
  if (value !== '') return parseDay(value);
  const today = toDayString(new Date());
  return parseDay(maximumDate && maximumDate < today ? maximumDate : today);
}

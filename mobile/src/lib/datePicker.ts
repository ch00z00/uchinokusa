import { router } from 'expo-router';
import { Keyboard } from 'react-native';

export type DateRequest = {
  /** シートの題名（欄の見出しと同じにする） */
  title: string;
  /** `YYYY-MM-DD`。空文字は未設定 */
  value: string;
  /** 選べる最初の日・最後の日（`YYYY-MM-DD`） */
  minimumDate?: string;
  maximumDate?: string;
  /** シートに「未設定に戻す」を出すか（任意の項目なら true） */
  clearable: boolean;
  /** 決めた日（未設定に戻したら空文字） */
  onChange: (value: string) => void;
};

// 日付のシート（/date）と、開いた欄（DateField）をつなぐ。choicePicker と同じく、開いた側の依頼を覚えておく
let request: DateRequest | null = null;

/** 日付のシートを開く。決めたら onChange が呼ばれる */
export function openDatePicker(next: DateRequest): void {
  Keyboard.dismiss();
  request = next;
  router.push('/date');
}

/** シートに出す依頼。アプリを開き直したあとなど、依頼がなければ null */
export function currentDateRequest(): DateRequest | null {
  return request;
}

/** シートで決めた日を、開いた欄に返す */
export function pickDate(value: string): void {
  request?.onChange(value);
  request = null;
}

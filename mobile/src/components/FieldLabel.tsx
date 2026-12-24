import { AppText, type AppTextProps } from './AppText';

/**
 * フォームの項目の名前（「作業の種類」「次の予定日」など。foundations.md の 5章の FieldLabel）。
 * `subheadline` の大きさを Semibold・`text/primary` にする。入力の文字（`body`）より小さくして、名前と中身を分ける。
 * はじめは `text/secondary` の細字だったが、黒の太字にしてフォームの構造を見えやすくした（2026-12-23 にユーザーが指示）
 */
export function FieldLabel({ style, ...props }: Omit<AppTextProps, 'variant' | 'color'>) {
  return <AppText variant="subheadline" style={[{ fontWeight: '600' }, style]} {...props} />;
}

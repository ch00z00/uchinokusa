import { fireEvent, render, screen } from '@testing-library/react-native';
import { router } from 'expo-router';

import '@/i18n';
import DateScreen from '@/app/(app)/date';
import { DateField } from '@/components/DateField';
import { openDatePicker } from '@/lib/datePicker';

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));
jest.mock('@expo/ui/community/datetime-picker', () => ({ DateTimePicker: () => null }));
jest.mock('expo-router', () => ({ router: { push: jest.fn(), back: jest.fn() }, Stack: { Screen: () => null } }));

describe('日付の欄（DateField。2026-12-22 に種類・置き場所と同じ行に改めた）', () => {
  it('日付を、灰色の背景の OS の部品ではなく、種類・置き場所と同じ行で出し、押すと日付のシートを開く', async () => {
    await render(<DateField label="購入日・お迎え日（任意）" value="2026-12-22" onChange={jest.fn()} />);
    await fireEvent.press(screen.getByRole('button', { name: /2026年12月22日\(火\)/ }));
    expect(router.push).toHaveBeenCalledWith('/date');
  });

  it('未設定なら「未設定」の行を出す（欄の下に「未設定に戻す」のボタンは置かない）', async () => {
    await render(<DateField label="購入日・お迎え日（任意）" value="" onChange={jest.fn()} />);
    expect(screen.getByRole('button', { name: /未設定/ })).toBeOnTheScreen();
    expect(screen.queryByRole('button', { name: '未設定に戻す' })).toBeNull();
  });
});

describe('日付のシート（/date）', () => {
  it('［決定］で選んだ日を欄に返し、閉じる', async () => {
    const onChange = jest.fn();
    openDatePicker({ title: '購入日・お迎え日', value: '2026-12-20', clearable: true, onChange });
    await render(<DateScreen />);
    await fireEvent.press(screen.getByRole('button', { name: '決定' }));
    expect(onChange).toHaveBeenCalledWith('2026-12-20');
    expect(router.back).toHaveBeenCalled();
  });

  it('任意の項目で日付が入っていれば、［未設定に戻す］で空にする', async () => {
    const onChange = jest.fn();
    openDatePicker({ title: '購入日・お迎え日', value: '2026-12-20', clearable: true, onChange });
    await render(<DateScreen />);
    await fireEvent.press(screen.getByRole('button', { name: '未設定に戻す' }));
    expect(onChange).toHaveBeenCalledWith('');
  });

  it('必須の項目（clearable でない）には、［未設定に戻す］を出さない', async () => {
    openDatePicker({ title: '実施日', value: '2026-12-20', clearable: false, onChange: jest.fn() });
    await render(<DateScreen />);
    expect(screen.queryByRole('button', { name: '未設定に戻す' })).toBeNull();
  });
});

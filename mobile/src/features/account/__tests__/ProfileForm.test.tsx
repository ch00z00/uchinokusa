import { fireEvent, render, screen } from '@testing-library/react-native';

import '@/i18n';
import { ApiError } from '@/api/errors';
import { ProfileForm } from '@/features/account/ProfileForm';

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));
// ヘッダーの ✓ は Stack.Screen の options で描くので、テストでは options の headerRight をそのまま描く
jest.mock('expo-router', () => {
  const { View } = jest.requireActual('react-native');
  return {
    router: { back: jest.fn() },
    Stack: {
      Screen: ({ options }: { options: { headerRight: () => unknown } }) => (
        <View>{options.headerRight() as never}</View>
      ),
    },
  };
});

const save = () => fireEvent.press(screen.getByRole('button', { name: '保存' }));

describe('プロフィールの編集（SET-02）', () => {
  it('前後の空白を除いた表示名を送る', async () => {
    const onSubmit = jest.fn();
    await render(<ProfileForm initialName="たろう" onSubmit={onSubmit} pending={false} error={null} />);
    await fireEvent.changeText(screen.getByLabelText('表示名'), '  はなこ  ');
    await save();
    expect(onSubmit).toHaveBeenCalledWith('はなこ');
  });

  it('空のときは送らず、入力欄の下に理由を出す', async () => {
    const onSubmit = jest.fn();
    await render(<ProfileForm initialName="たろう" onSubmit={onSubmit} pending={false} error={null} />);
    await fireEvent.changeText(screen.getByLabelText('表示名'), '   ');
    await save();
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText('名前を入力してください')).toBeTruthy();
  });

  it('31文字以上は送らない', async () => {
    const onSubmit = jest.fn();
    await render(<ProfileForm initialName="たろう" onSubmit={onSubmit} pending={false} error={null} />);
    await fireEvent.changeText(screen.getByLabelText('表示名'), 'あ'.repeat(31));
    await save();
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByText('30文字以内で入力してください')).toBeTruthy();
  });

  it('サーバーの入力のエラーも、入力欄の下に出す', async () => {
    const error = new ApiError({
      status: 422,
      code: 'validation_failed',
      message: '',
      fields: { displayName: 'too_long' },
    });
    await render(<ProfileForm initialName="たろう" onSubmit={jest.fn()} pending={false} error={error} />);
    expect(screen.getByText('30文字以内で入力してください')).toBeTruthy();
  });
});

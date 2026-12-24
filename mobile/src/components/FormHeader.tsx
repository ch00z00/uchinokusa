import { router, Stack } from 'expo-router';
import { useTranslation } from 'react-i18next';

import { confirm } from '@/lib/confirm';
import { useTheme } from '@/theme';

import { HeaderIconButton } from './HeaderIconButton';

type Props = {
  /** 保存のボタンの読み上げの名前（「保存」「植物を登録」など） */
  saveLabel: string;
  onSave: () => void;
  /** 保存の途中、または保存できないとき true（✓ を押せなくする） */
  saveDisabled?: boolean;
  /** 入力を変えたか。変えていれば、✕ で閉じる前に確かめ、下に引いて閉じる操作を止める */
  dirty: boolean;
};

const closeSymbol = { ios: 'xmark', android: 'close' };
const saveSymbol = { ios: 'checkmark', android: 'check' };

/**
 * フォームのモーダル・シートのヘッダー（foundations.md の 5章の FormHeader）。左に ✕（閉じる）、右に ✓（保存）を置く。
 * フォームの下の保存のボタンの代わり（2026-12-23 にユーザーが指示。操作の仕方が直感的に伝わるように）。
 * iOS 26 は OS のヘッダーのボタン（✕ は標準のガラスの丸、✓ は accent で塗った丸）で描く（design.md の OS の層）。
 * Android と iOS 26 より前は、HeaderIconButton で同じ形を描く
 */
export function FormHeader({ saveLabel, onSave, saveDisabled = false, dirty }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const closeLabel = t('common.close');

  const close = async () => {
    if (dirty) {
      const ok = await confirm({
        title: t('form.discard.title'),
        message: t('form.discard.message'),
        confirmLabel: t('form.discard.confirm'),
        cancelLabel: t('form.discard.cancel'),
        destructive: true,
      });
      if (!ok) return;
    }
    router.back();
  };

  return (
    <Stack.Screen
      options={{
        // 入力を変えたあとは、下に引いても閉じない（✕ から確かめて閉じる。iOS の標準のふるまい）
        gestureEnabled: !dirty,
        headerLeft: () => (
          <HeaderIconButton label={closeLabel} symbol={closeSymbol} prominent={false} onPress={() => void close()} />
        ),
        headerRight: () => (
          <HeaderIconButton label={saveLabel} symbol={saveSymbol} prominent disabled={saveDisabled} onPress={onSave} />
        ),
        unstable_headerLeftItems: () => [
          {
            type: 'button',
            label: closeLabel,
            accessibilityLabel: closeLabel,
            icon: { type: 'sfSymbol', name: closeSymbol.ios as never },
            variant: 'plain',
            onPress: () => void close(),
          },
        ],
        unstable_headerRightItems: () => [
          {
            type: 'button',
            label: saveLabel,
            accessibilityLabel: saveLabel,
            icon: { type: 'sfSymbol', name: saveSymbol.ios as never },
            variant: 'prominent',
            tintColor: theme.color.accent.default,
            disabled: saveDisabled,
            onPress: onSave,
          },
        ],
      }}
    />
  );
}

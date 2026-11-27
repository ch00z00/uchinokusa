import { SymbolView, type SymbolViewProps } from 'expo-symbols';
import { Pressable, View } from 'react-native';

import { useTheme } from '@/theme';

import { useHeaderHitArea } from './HeaderTextButton';

type Props = {
  /** 読み上げと、ヘッダーに入りきらないときのメニューに出す名前（「追加」など） */
  label: string;
  /** iOS は SF Symbols、Android は Material Symbols の名前 */
  symbol: { ios: string; android: string };
  onPress: () => void;
};

type Options = Props & {
  /** 丸い背景の色（iOS の prominent のボタンは、この色で塗る）。color/accent を渡す */
  tintColor: string;
};

/**
 * ヘッダーの右に置く、アクセントの色で塗った丸いアイコンのボタン（「追加」の「＋」など。19.4）。
 * iOS 26 は OS のヘッダーのボタン（prominent）で描き、背景も OS が付ける（自作しない。design.md の OS の層）。
 * Android と iOS 26 より前は、同じ見た目をアプリの部品で描く
 */
export function headerRightIconButton({ label, symbol, onPress, tintColor }: Options) {
  return {
    headerRight: () => <HeaderIconButton label={label} symbol={symbol} onPress={onPress} />,
    unstable_headerRightItems: () => [
      {
        type: 'button' as const,
        label,
        accessibilityLabel: label,
        icon: { type: 'sfSymbol' as const, name: symbol.ios as never },
        variant: 'prominent' as const,
        tintColor,
        onPress,
      },
    ],
  };
}

function HeaderIconButton({ label, symbol, onPress }: Props) {
  const theme = useTheme();
  const hitArea = useHeaderHitArea();
  const size = theme.size.icon.lg;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={onPress} style={hitArea}>
      <View
        style={{
          width: size,
          height: size,
          borderRadius: theme.radius.full,
          backgroundColor: theme.color.accent.default,
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <SymbolView
          name={symbol as SymbolViewProps['name']}
          size={theme.size.icon.sm}
          tintColor={theme.color.onAccent}
          style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
        />
      </View>
    </Pressable>
  );
}

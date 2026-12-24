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
  /**
   * true（既定）：アクセントの色で塗った丸（「追加」など、その画面の主な操作）。
   * false：OS の標準の形（iOS 26 はガラスの丸、アイコンはアクセントの色。「編集」など）
   */
  prominent?: boolean;
  /** 丸い背景の色（iOS の prominent のボタンは、この色で塗る）。color/accent を渡す */
  tintColor: string;
};

/**
 * ヘッダーの右に置くアイコンのボタン（「追加」の「＋」、「編集」の鉛筆など。19.4）。
 * iOS 26 は OS のヘッダーのボタン（prominent）で描き、背景も OS が付ける（自作しない。design.md の OS の層）。
 * Android と iOS 26 より前は、同じ見た目をアプリの部品で描く
 */
export function headerRightIconButton(options: Options) {
  return headerRightIconButtons([options]);
}

/**
 * ヘッダーの右に、アイコンのボタンをいくつか並べる（置き場所の一覧の「ⓘ」と「＋」など）。
 * 渡した順に左から並ぶ。いちばん右に、その画面の主な操作（prominent）を置く
 */
export function headerRightIconButtons(buttons: Options[]) {
  return {
    headerRight: () => (
      <View style={{ flexDirection: 'row', alignItems: 'center' }}>
        {buttons.map(({ label, symbol, onPress, prominent = true }) => (
          <HeaderIconButton key={label} label={label} symbol={symbol} onPress={onPress} prominent={prominent} />
        ))}
      </View>
    ),
    unstable_headerRightItems: () =>
      buttons.map(({ label, symbol, onPress, tintColor, prominent = true }) => ({
        type: 'button' as const,
        label,
        accessibilityLabel: label,
        icon: { type: 'sfSymbol' as const, name: symbol.ios as never },
        variant: prominent ? ('prominent' as const) : ('plain' as const),
        tintColor,
        onPress,
      })),
  };
}

/** Android と iOS 26 より前の、ヘッダーのアイコンのボタン。disabled のあいだは薄くする */
export function HeaderIconButton({
  label,
  symbol,
  onPress,
  prominent,
  disabled = false,
}: Props & { prominent: boolean; disabled?: boolean }) {
  const theme = useTheme();
  const hitArea = useHeaderHitArea();
  const size = theme.size.icon.lg;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      disabled={disabled}
      onPress={onPress}
      style={[hitArea, { opacity: disabled ? 0.4 : 1 }]}
    >
      <View
        style={{
          width: size,
          height: size,
          borderRadius: theme.radius.full,
          backgroundColor: prominent ? theme.color.accent.default : 'transparent',
          alignItems: 'center',
          justifyContent: 'center',
        }}
      >
        <SymbolView
          name={symbol as SymbolViewProps['name']}
          size={theme.size.icon.sm}
          tintColor={prominent ? theme.color.onAccent : theme.color.accent.default}
          style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
        />
      </View>
    </Pressable>
  );
}

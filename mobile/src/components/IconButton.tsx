import { GlassView, isLiquidGlassAvailable } from 'expo-glass-effect';
import { SymbolView, type SymbolViewProps } from 'expo-symbols';
import { Pressable, StyleSheet, View } from 'react-native';

import { useTheme } from '@/theme';

type Props = {
  /** 読み上げのラベル（「編集」など）。アイコンだけのボタンなので必ず付ける */
  label: string;
  symbol: SymbolViewProps['name'];
  onPress: () => void;
  disabled?: boolean;
};

/**
 * 画面の中に置く、アイコンだけのボタン（アプリの層。foundations.md の 5章）。
 * アイコンだけだと押せるとわかりにくいので、丸の背景を付ける。形は、植物の詳細の右上の「編集」（OS のヘッダーのボタン）に合わせる
 * （2026-12-23 にユーザーが指示。アクセントの色の枠の丸は、周りと調和しなかった）。
 * - iOS 26：OS のガラス（GlassView）の丸。影も OS が付ける
 * - Android と iOS 26 より前：白い丸に、薄い影を付ける
 * ヘッダーのアイコンのボタンは、OS の部品（HeaderIconButton）を使う。
 * ほかのボタンの中に入れない（入れ子にすると、iOS が1つのボタンとして読み上げ、このボタンを選べない）
 */
export function IconButton({ label, symbol, onPress, disabled }: Props) {
  const theme = useTheme();
  const glass = isLiquidGlassAvailable();
  const circle = {
    width: theme.size.tapMin,
    height: theme.size.tapMin,
    borderRadius: theme.radius.full,
  };
  const icon = (
    <SymbolView
      name={symbol}
      size={theme.size.icon.md}
      tintColor={theme.color.accent.default}
      style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
    />
  );
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled }}
      disabled={disabled}
      onPress={onPress}
      // 押している間と無効のときは、Button と同じく薄くする
      style={({ pressed }) => (pressed || disabled) && styles.dimmed}
    >
      {glass ? (
        <GlassView isInteractive style={[styles.center, circle]}>
          {icon}
        </GlassView>
      ) : (
        <View style={[styles.center, styles.shadow, circle, { backgroundColor: theme.color.bg.surface }]}>{icon}</View>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  center: { alignItems: 'center', justifyContent: 'center' },
  // OS のガラスがないときの代わり。影のトークンはない（foundations.md の 3章。カードには影を付けない）ので、このボタンだけの値にする
  shadow: {
    shadowColor: '#000',
    shadowOpacity: 0.12,
    shadowRadius: 6,
    shadowOffset: { width: 0, height: 2 },
    elevation: 3,
  },
  dimmed: { opacity: 0.6 },
});

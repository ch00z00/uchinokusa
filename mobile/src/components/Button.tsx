import { SymbolView, type SymbolViewProps } from 'expo-symbols';
import { ActivityIndicator, Pressable, StyleSheet, View, type PressableProps } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

export type ButtonProps = Omit<PressableProps, 'children' | 'style'> & {
  title: string;
  /**
   * primary：アクセントの背景（主な操作）。secondary：アクセントの枠だけ。
   * destructive：赤（`color/danger`）の枠だけ。削除など取り消せない操作に使い、押したら OS の確認のアラートを出す
   */
  variant?: 'primary' | 'secondary' | 'destructive';
  /** 文字の前に置くアイコン（削除のゴミ箱、アーカイブの箱など） */
  icon?: SymbolViewProps['name'];
  loading?: boolean;
};

/** アプリの層のボタン（foundations.md の 5章） */
export function Button({ title, variant = 'primary', icon, loading = false, disabled, ...props }: ButtonProps) {
  const theme = useTheme();
  const primary = variant === 'primary';
  const tint =
    variant === 'primary'
      ? theme.color.onAccent
      : variant === 'destructive'
        ? theme.color.danger
        : theme.color.accent.default;
  const textColor = variant === 'primary' ? 'onAccent' : variant === 'destructive' ? 'danger' : 'accent';
  const isDisabled = disabled || loading;

  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ disabled: isDisabled, busy: loading }}
      disabled={isDisabled}
      style={({ pressed }) => [
        styles.base,
        {
          minHeight: theme.size.tapMin,
          paddingHorizontal: theme.space.lg,
          borderRadius: theme.radius.md,
          borderWidth: theme.borderWidth.hairline,
          borderColor: variant === 'destructive' ? theme.color.danger : theme.color.accent.default,
          backgroundColor: primary ? theme.color.accent.default : 'transparent',
        },
        // 押している間と無効のときは、色を足さずに薄くする（新しい色のトークンを増やさない）
        (pressed || isDisabled) && styles.dimmed,
      ]}
      {...props}
    >
      {loading ? (
        <ActivityIndicator color={tint} />
      ) : (
        <View style={[styles.content, { gap: theme.space.sm }]}>
          {icon && (
            <SymbolView
              name={icon}
              size={theme.size.icon.md}
              tintColor={tint}
              style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
            />
          )}
          <AppText variant="headline" color={textColor}>
            {title}
          </AppText>
        </View>
      )}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  base: {
    alignItems: 'center',
    justifyContent: 'center',
  },
  content: {
    flexDirection: 'row',
    alignItems: 'center',
  },
  dimmed: {
    opacity: 0.6,
  },
});

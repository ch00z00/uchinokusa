import { SymbolView } from 'expo-symbols';
import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

export type ListRowProps = {
  title: string;
  /** 右側の補足（現在の値など） */
  detail?: string;
  /** 題名の下の補足 */
  subtitle?: string;
  /**
   * 行の下に、幅いっぱいで添える補足（地域の行の天気の状態など）。渡すと、右の値（detail）を題名と同じ1行目に置き、
   * 補足が右の値に押されて折り返さないようにする
   */
  note?: string;
  /** 補足の下に置くもの（注意の行など） */
  footer?: ReactNode;
  /** 項目の左に置くもの（作業の種類のアイコンなど） */
  leading?: ReactNode;
  /** 題名の右に置くもの（バッジなど） */
  accessory?: ReactNode;
  /** 項目の右端に置く操作（「取り消す」のボタンなど）。置くときは、項目そのものは押せなくする（onPress を渡さない） */
  trailing?: ReactNode;
  /** 選択中の印（一覧から1つを選ぶとき） */
  selected?: boolean;
  /** 取り消せない操作（削除・退出など）。文字を color/danger にする */
  destructive?: boolean;
  /** 削除の操作。先頭にごみ箱のアイコン（color/danger）を付ける（19.4。アプリ全体の削除の行で使う） */
  deleteIcon?: boolean;
  /** 一覧の中の操作（「＋ 新しい置き場所」など）。文字を color/accent にする */
  accent?: boolean;
  /** 押すと別の画面に進むなら true（右に「›」を出す） */
  navigates?: boolean;
  onPress?: () => void;
  disabled?: boolean;
  accessibilityHint?: string;
  /**
   * 項目ごとの角丸のカードにする（植物の一覧・タスク・履歴・メモなど、ものを並べる一覧。19.4）。
   * 左右に space/lg の余白をとり、角丸 radius/lg、border/subtle の枠で囲む。並べる側で、カードの間を space/sm 空ける
   */
  card?: boolean;
  /**
   * 項目ごと目立たせる（期限切れのタスクなど）。地を accent/subtle にし、行なら左に status/overdue の帯を、
   * カードなら枠そのものを status/overdue の太い線にする。色だけに頼らず、言葉（バッジなど）もいっしょに出す
   */
  emphasized?: boolean;
};

/**
 * 一覧の項目（アプリの層。foundations.md の 5章）。設定の項目、世帯・メンバーの一覧、選択肢の一覧で使う。
 * 高さは 44pt 以上、背景は color/bg/surface、下に区切り線。card なら、項目ごとの角丸のカード
 */
export function ListRow({
  title,
  detail,
  subtitle,
  note,
  footer,
  leading,
  accessory,
  trailing,
  selected,
  destructive,
  deleteIcon,
  accent,
  navigates,
  onPress,
  disabled,
  accessibilityHint,
  card,
  emphasized,
}: ListRowProps) {
  const theme = useTheme();
  // 枠・帯の太さ。そのぶん内側を狭めて、中身の位置をほかの項目とそろえる
  const edge = card
    ? emphasized
      ? theme.borderWidth.thick
      : theme.borderWidth.hairline
    : emphasized
      ? theme.borderWidth.emphasis
      : 0;
  return (
    <Pressable
      // 押せない項目（右端のボタンで操作する項目など）は、読み上げでボタンと伝えない
      accessibilityRole={onPress ? 'button' : undefined}
      accessibilityState={onPress ? { disabled, selected } : { selected }}
      accessibilityHint={accessibilityHint}
      disabled={disabled || !onPress}
      onPress={onPress}
      style={({ pressed }) => [
        styles.row,
        {
          minHeight: theme.size.tapMin,
          paddingHorizontal: theme.space.lg - (card ? edge : 0),
          paddingLeft: theme.space.lg - edge,
          paddingVertical: theme.space.md - (card ? edge : 0),
          gap: theme.space.sm,
          backgroundColor: pressed
            ? theme.color.bg.subtle
            : emphasized
              ? theme.color.accent.subtle
              : theme.color.bg.surface,
        },
        card
          ? {
              marginHorizontal: theme.space.lg,
              borderRadius: theme.radius.lg,
              borderWidth: edge,
              borderColor: emphasized ? theme.color.status.overdue : theme.color.border.subtle,
            }
          : {
              borderLeftWidth: edge,
              borderLeftColor: theme.color.status.overdue,
              borderBottomColor: theme.color.border.subtle,
              borderBottomWidth: theme.borderWidth.hairline,
            },
        disabled && styles.dimmed,
      ]}
    >
      {deleteIcon ? (
        <SymbolView
          name={{ ios: 'trash', android: 'delete' }}
          size={theme.size.icon.md}
          tintColor={theme.color.danger}
          style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        />
      ) : (
        leading
      )}
      <View style={[styles.main, { gap: theme.space.xs }]}>
        <View testID="list-row-title-line" style={[styles.titleLine, { gap: theme.space.sm }]}>
          <AppText color={destructive ? 'danger' : accent ? 'accent' : 'primary'} style={styles.shrink}>
            {title}
          </AppText>
          {accessory}
          {note !== undefined && detail !== undefined && (
            <AppText color="secondary" numberOfLines={1} style={[styles.shrink, styles.pushRight]}>
              {detail}
            </AppText>
          )}
        </View>
        {subtitle && (
          <AppText variant="footnote" color="secondary">
            {subtitle}
          </AppText>
        )}
        {note !== undefined && (
          <AppText variant="footnote" color="secondary">
            {note}
          </AppText>
        )}
        {footer}
      </View>
      {note === undefined && detail !== undefined && (
        <AppText color="secondary" numberOfLines={1} style={styles.shrink}>
          {detail}
        </AppText>
      )}
      {/* TODO：OS のシンボル（checkmark / chevron.right）にする（SettingsHeaderButton と同じく、アイコンの導入のあと） */}
      {selected && <AppText color="accent">✓</AppText>}
      {navigates && <AppText color="tertiary">›</AppText>}
      {trailing}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', alignItems: 'center' },
  main: { flex: 1 },
  titleLine: { flexDirection: 'row', alignItems: 'center', flexWrap: 'wrap' },
  shrink: { flexShrink: 1 },
  pushRight: { marginLeft: 'auto' },
  dimmed: { opacity: 0.6 },
});

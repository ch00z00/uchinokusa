import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type AccessibilityActionEvent, type AccessibilityActionInfo, Pressable, StyleSheet, View } from 'react-native';

import type { CareKind } from '@/features/task/careTask';
import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { CareKindCircle } from './CareKindCircle';
import { OverdueBadge } from './OverdueBadge';

/** カードに出す提案（「今日は不要」・「条件つき」）。種類の名前と文 */
export type TaskCardSuggestion = { kind: 'avoid' | 'conditional'; text: string };

type Props = {
  kind: CareKind;
  /** 植物名 */
  title: string;
  /** 作業の名前・置き場所・予定日をつないだ1行 */
  meta: string;
  /** 予定日を過ぎた日数。0 なら出さない */
  overdueDays: number;
  /** 実行条件（例：土の表面が乾いていたら） */
  conditionText?: string;
  suggestion?: TaskCardSuggestion;
  /** 右に置く印（選択モードの SelectionCheck）。カードの押せる範囲の中に置く */
  trailing?: ReactNode;
  /**
   * 右に置くボタン（完了のボタン。閲覧者には渡さない）。カードの押せる範囲の外に並べる
   * （押せる部品の中に押せる部品を入れると、iOS の読み上げ・UI テストから中のボタンが見えなくなるため）
   */
  action?: ReactNode;
  onPress?: () => void;
  /** 選択モードで選んでいるか（読み上げに伝える。印は trailing の SelectionCheck） */
  selected?: boolean;
  /** 長押し（スキップなどのメニュー。Android。iOS は MenuView で包んで出す） */
  onLongPress?: () => void;
  accessibilityHint?: string;
  /** 読み上げのアクション（長押しのメニューと同じ操作を、VoiceOver・TalkBack から選べるようにする） */
  accessibilityActions?: AccessibilityActionInfo[];
  onAccessibilityAction?: (event: AccessibilityActionEvent) => void;
};

/**
 * 今日やることのタスク（アプリの層。foundations.md の 5章の TaskCard。TODAY-01、要件9-2〜9-4・19-4）。
 * 「今日は不要」は地を bg/subtle にして通常のタスクと区別し、種類の名前でも示す（色だけに頼らない）
 */
export function TaskCard({
  kind,
  title,
  meta,
  overdueDays,
  conditionText,
  suggestion,
  trailing,
  action,
  onPress,
  onLongPress,
  selected,
  accessibilityHint,
  accessibilityActions,
  onAccessibilityAction,
}: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const notNeeded = suggestion?.kind === 'avoid';
  // 押している間はカード全体（右のボタンの周りも）の地を変える
  const [pressed, setPressed] = useState(false);
  return (
    <View
      style={[
        styles.card,
        {
          borderRadius: theme.radius.lg,
          backgroundColor: notNeeded || pressed ? theme.color.bg.subtle : theme.color.bg.surface,
          borderWidth: theme.borderWidth.hairline,
          borderColor: theme.color.border.subtle,
        },
      ]}
    >
      <Pressable
        accessibilityRole={onPress ? 'button' : undefined}
        accessibilityHint={accessibilityHint}
        accessibilityState={selected === undefined ? undefined : { selected }}
        accessibilityActions={accessibilityActions}
        onAccessibilityAction={onAccessibilityAction}
        disabled={!onPress}
        onPress={onPress}
        onLongPress={onLongPress}
        onPressIn={() => setPressed(true)}
        onPressOut={() => setPressed(false)}
        style={[
          styles.body,
          { gap: theme.space.md, padding: theme.space.lg, paddingRight: action ? theme.space.md : theme.space.lg },
        ]}
      >
        {/* 地を作業の種類の色にし、アイコンは白抜き（植物の一覧のカード・カレンダーの完了の印とそろえる。19.4） */}
        <CareKindCircle kind={kind} />
        <View style={[styles.main, { gap: theme.space.xs }]}>
          {suggestion && (
            <View style={{ gap: theme.space.xs, paddingBottom: theme.space.xs }}>
              <AppText variant="subheadline" style={{ color: theme.color.suggestion[suggestion.kind] }}>
                {t(`suggestion.kind.${suggestion.kind}`)}
              </AppText>
              <AppText variant="callout" color="secondary">
                {suggestion.text}
              </AppText>
            </View>
          )}
          <AppText variant="headline">{title}</AppText>
          {/* 期限切れは、植物名の下の行に出す（名前の長さで位置が変わらないように。19.4） */}
          {overdueDays > 0 && <OverdueBadge days={overdueDays} />}
          <AppText variant="subheadline" color="secondary">
            {meta}
          </AppText>
          {conditionText && <AppText variant="callout">{conditionText}</AppText>}
        </View>
        {trailing && <View style={styles.trailing}>{trailing}</View>}
      </Pressable>
      {action && <View style={[styles.trailing, { paddingRight: theme.space.lg }]}>{action}</View>}
    </View>
  );
}

const styles = StyleSheet.create({
  card: { flexDirection: 'row', overflow: 'hidden' },
  body: { flex: 1, flexDirection: 'row', alignItems: 'flex-start' },
  main: { flex: 1 },
  trailing: { alignSelf: 'center' },
});

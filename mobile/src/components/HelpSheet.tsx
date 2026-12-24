import { Stack } from 'expo-router';
import { useHeaderHeight } from 'expo-router/build/react-navigation/elements/index';
import { View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';
import { IconCircle } from './IconCircle';

export type HelpItem = {
  key: string;
  symbol: { ios: string; android: string };
  /** 項目の題名（どの画面・どの操作か） */
  title: string;
  /** 何ができるか */
  body: string;
};

/**
 * 説明のシートの中身（OS のシートに入れる。アプリの層）。ヘッダーの「ⓘ」から開く。
 * 先頭に一言の前置きを置き、その下に「どの画面で・何ができるか」を、アイコン付きのカードで2〜4個並べる
 * （TODAY-07 長押しアクションの説明の形。2026-12-23 にユーザーが、画面の説明文もこの形にするように指示）。
 * シートは中身の高さで開く（_layout.tsx の fitToContents）ので、スクロールの入れ物にしない。
 * シートの地は不透明にする（後ろの一覧のカードが透けて重なり、読みづらかった。2026-12-23 にユーザーが指示）
 */
export function HelpSheet({ lead, items }: { lead: string; items: readonly HelpItem[] }) {
  const theme = useTheme();
  // スクロールの入れ物でないと、OS の見出しの下に自動で下がらないので、見出しの高さぶん下げる
  const headerHeight = useHeaderHeight();
  return (
    // 最後の項目の下に、少し余白を残す（2026-12-18 にユーザーが指示）
    <View
      style={{
        backgroundColor: theme.color.bg.base,
        padding: theme.space.lg,
        paddingTop: headerHeight + theme.space.sm,
        paddingBottom: theme.space.xl,
        gap: theme.space.sm,
      }}
    >
      <Stack.Screen options={{ contentStyle: { backgroundColor: theme.color.bg.base } }} />
      <AppText color="secondary" style={{ paddingBottom: theme.space.sm }}>
        {lead}
      </AppText>
      {items.map((item) => (
        // 各項目を、地のあるカードにする（2026-11-30 にユーザーが決定）
        <View
          key={item.key}
          style={{
            flexDirection: 'row',
            alignItems: 'center',
            gap: theme.space.md,
            padding: theme.space.lg,
            borderRadius: theme.radius.lg,
            borderWidth: theme.borderWidth.hairline,
            borderColor: theme.color.border.subtle,
            backgroundColor: theme.color.bg.surface,
          }}
        >
          <IconCircle symbol={item.symbol} />
          <View style={{ flex: 1, gap: theme.space.xs }}>
            <AppText variant="headline">{item.title}</AppText>
            <AppText variant="subheadline" color="secondary">
              {item.body}
            </AppText>
          </View>
        </View>
      ))}
    </View>
  );
}

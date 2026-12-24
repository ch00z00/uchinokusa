import { SegmentedControl } from '@expo/ui/community/segmented-control';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { StyleSheet, Text, View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

type Tab<K extends string> = { key: K; label: string; count?: number };

type Props<K extends string> = {
  tabs: readonly Tab<K>[];
  selected: K;
  onChange: (key: K) => void;
  /** 切り替え全体の読み上げの名前 */
  accessibilityLabel: string;
};

/** OS のセグメントの文字の大きさ（チップを置く位置を測るのに使う。iOS の標準） */
const segmentFontSize = 13;

/**
 * 画面の中のメインの切り替え（foundations.md の 5章の SegmentTabs）。ホームの「お手入れ」「提案」に使う。
 * OS のセグメントの切り替え（design.md の OS の層。大きさは、フォームの中のセグメントと同じ）。
 * 件数は、OS が中央に置いた名前のすぐ右に、アプリの件数のチップを重ねる
 * （選んだセグメントは accent の地、ほかは accent/subtle の地。2026-12-23 にユーザーが指示）。
 * OS のセグメントは文字の大きさ・色を変えられず、子のビューも置けないので、チップの位置は、同じ大きさの文字の幅を測って決める。
 * 名前の後ろに空白を入れて名前とチップをまとめて中央に置こうとしたが、OS は末尾の空白を数えずに名前だけを中央に置くのでやめた
 */
export function SegmentTabs<K extends string>({ tabs, selected, onChange, accessibilityLabel }: Props<K>) {
  const { t } = useTranslation();
  const theme = useTheme();
  const selectedIndex = tabs.findIndex((tab) => tab.key === selected);
  const [size, setSize] = useState({ width: 0, height: 0 });
  // 名前の文字の幅（チップを名前のすぐ右に置くため）
  const [nameWidths, setNameWidths] = useState<Record<string, number>>({});
  const segmentWidth = tabs.length > 0 ? size.width / tabs.length : 0;
  const chipHeight = theme.size.icon.md;

  return (
    <View onLayout={(e) => setSize(e.nativeEvent.layout)}>
      <SegmentedControl
        accessibilityLabel={accessibilityLabel}
        values={tabs.map((tab) => tab.label)}
        selectedIndex={selectedIndex}
        onChange={(e) => {
          const tab = tabs[e.nativeEvent.selectedSegmentIndex];
          if (tab) onChange(tab.key);
        }}
      />
      {tabs.map((tab, index) => {
        const count = tab.count ?? 0;
        if (count === 0) return null;
        const active = tab.key === selected;
        const nameWidth = nameWidths[tab.key];
        // 名前はセグメントの中央にあるので、名前の右端は中心から名前の幅の半分だけ右。そこから space/xs 空ける
        const left = nameWidth !== undefined ? segmentWidth * (index + 0.5) + nameWidth / 2 + theme.space.xs : 0;
        return (
          // セグメントと同じ広さに重ねる（幅のない入れ物だと、測る文字が1文字ずつ折り返して幅を測れない）。押す操作は下のセグメントへ通す
          <View key={tab.key} pointerEvents="none" style={StyleSheet.absoluteFill}>
            {/* 幅を測るための、見えない文字（OS のセグメントと同じ大きさ） */}
            <Text
              numberOfLines={1}
              style={{ position: 'absolute', opacity: 0, fontSize: segmentFontSize, fontWeight: '600' }}
              onLayout={(e) => {
                const { width } = e.nativeEvent.layout;
                setNameWidths((prev) => (prev[tab.key] === width ? prev : { ...prev, [tab.key]: width }));
              }}
            >
              {tab.label}
            </Text>
            {nameWidth !== undefined && size.width > 0 && (
              <View
                // セグメントの名前には件数がないので、読み上げはチップで「お手入れ、3件」と伝える
                accessible
                accessibilityLabel={t('segmentTabs.a11yLabel', { label: tab.label, count })}
                style={{
                  position: 'absolute',
                  top: (size.height - chipHeight) / 2,
                  left,
                  minWidth: chipHeight,
                  height: chipHeight,
                  paddingHorizontal: theme.space.xs,
                  borderRadius: theme.radius.full,
                  alignItems: 'center',
                  justifyContent: 'center',
                  backgroundColor: active ? theme.color.accent.default : theme.color.accent.subtle,
                }}
              >
                <AppText
                  variant="footnote"
                  style={{
                    fontWeight: '700',
                    fontVariant: ['tabular-nums'],
                    color: active ? theme.color.onAccent : theme.color.accent.default,
                  }}
                >
                  {count}
                </AppText>
              </View>
            )}
          </View>
        );
      })}
    </View>
  );
}

import { useTranslation } from 'react-i18next';
import { Pressable, View } from 'react-native';

import { useTheme } from '@/theme';

import { AppText } from './AppText';

type Tab<K extends string> = { key: K; label: string; count?: number };

type Props<K extends string> = {
  tabs: readonly Tab<K>[];
  selected: K;
  onChange: (key: K) => void;
};

/**
 * 画面の中の切り替え（アプリの層。foundations.md の 5章の SegmentTabs）。ホームの「タスク」「提案」に使う。
 * 件数をチップで出したいので、OS のセグメントの切り替えではなく自作する（OS の部品はチップを出せない。
 * 2026-12-20 にユーザーが選んだ）。タブは横いっぱいに同じ幅で並べ、名前を中央に置く。
 * 選んだタブは文字を濃くして、タブの幅いっぱいに下線を引き、件数のチップは1件以上のときだけ出す
 */
export function SegmentTabs<K extends string>({ tabs, selected, onChange }: Props<K>) {
  const { t } = useTranslation();
  const theme = useTheme();
  return (
    <View
      accessibilityRole="tablist"
      style={{
        flexDirection: 'row',
        borderBottomWidth: theme.borderWidth.hairline,
        borderBottomColor: theme.color.border.subtle,
      }}
    >
      {tabs.map((tab) => {
        const active = tab.key === selected;
        const count = tab.count ?? 0;
        return (
          <Pressable
            key={tab.key}
            accessibilityRole="tab"
            accessibilityLabel={
              tab.count === undefined ? tab.label : t('segmentTabs.a11yLabel', { label: tab.label, count })
            }
            accessibilityState={{ selected: active }}
            onPress={() => onChange(tab.key)}
            // 横いっぱいに、タブを同じ幅で並べる（2026-12-20 にユーザーが指示）
            style={{ flex: 1, minHeight: theme.size.tapMin, justifyContent: 'flex-end' }}
          >
            <View
              style={{
                flexDirection: 'row',
                alignItems: 'center',
                justifyContent: 'center',
                gap: theme.space.xs,
                paddingBottom: theme.space.sm,
              }}
            >
              <AppText variant="headline" color={active ? 'primary' : 'secondary'}>
                {tab.label}
              </AppText>
              {count > 0 && (
                <View
                  style={{
                    minWidth: theme.size.icon.md,
                    paddingHorizontal: theme.space.xs,
                    borderRadius: theme.radius.full,
                    alignItems: 'center',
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
            {/* 選んだタブの下線（下の区切り線に重ねる） */}
            <View
              style={{
                height: theme.borderWidth.thick,
                marginBottom: -theme.borderWidth.hairline,
                borderRadius: theme.radius.full,
                backgroundColor: active ? theme.color.accent.default : 'transparent',
              }}
            />
          </Pressable>
        );
      })}
    </View>
  );
}

import { useHeaderHeight } from 'expo-router/build/react-navigation/elements/index';
import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import { AppText } from '@/components/AppText';
import { IconCircle } from '@/components/IconCircle';
import { useTheme } from '@/theme';

// TODAY-07 長押しアクションの説明（OS のシート。19.4）。今日（TODAY-01）のヘッダーの「ⓘ」から開く
const actions = [
  { key: 'skip', ios: 'forward.end', android: 'skip_next' },
  { key: 'record', ios: 'calendar', android: 'calendar_today' },
  { key: 'select', ios: 'checkmark.circle', android: 'check_circle' },
  { key: 'open_plant', ios: 'leaf', android: 'potted_plant' },
] as const;

const menuTitle = {
  skip: 'today.menu.skip',
  record: 'today.menu.record',
  select: 'today.menu.select',
  open_plant: 'today.menu.open',
} as const;

export default function TodayHelpScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  // スクロールの入れ物でないと、OS の見出しの下に自動で下がらないので、見出しの高さぶん下げる
  const headerHeight = useHeaderHeight();
  return (
    // シートは中身の高さで開く（_layout.tsx の fitToContents）ので、スクロールの入れ物にしない。
    // 最後の項目の下に、少し余白を残す（2026-12-18 にユーザーが指示）
    <View
      style={{
        padding: theme.space.lg,
        paddingTop: headerHeight + theme.space.sm,
        paddingBottom: theme.space.xl,
        gap: theme.space.sm,
      }}
    >
      <AppText color="secondary" style={{ paddingBottom: theme.space.sm }}>
        {t('today.help.lead')}
      </AppText>
      {actions.map((action) => (
        // 各アクションを、地のあるカードにする（シートは背景が透けるので、文字を読みやすくする。2026-11-30 にユーザーが決定）
        <View
          key={action.key}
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
          <IconCircle symbol={{ ios: action.ios, android: action.android }} />
          <View style={{ flex: 1, gap: theme.space.xs }}>
            <AppText variant="headline">{t(menuTitle[action.key])}</AppText>
            <AppText variant="subheadline" color="secondary">
              {t(`today.help.${action.key}`)}
            </AppText>
          </View>
        </View>
      ))}
    </View>
  );
}

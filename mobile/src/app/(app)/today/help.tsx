import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { ScrollView, View } from 'react-native';

import { AppText } from '@/components/AppText';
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
  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ padding: theme.space.lg, gap: theme.space.lg }}
    >
      <AppText color="secondary">{t('today.help.lead')}</AppText>
      {actions.map((action) => (
        <View key={action.key} style={{ gap: theme.space.sm }}>
          <View style={{ flexDirection: 'row', gap: theme.space.md }}>
            <SymbolView
              name={{ ios: action.ios, android: action.android }}
              size={theme.size.icon.md}
              tintColor={theme.color.accent.default}
              style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
              accessibilityElementsHidden
              importantForAccessibility="no-hide-descendants"
            />
            <View style={{ flex: 1, gap: theme.space.xs }}>
              <AppText variant="headline">{t(menuTitle[action.key])}</AppText>
              <AppText color="secondary">{t(`today.help.${action.key}`)}</AppText>
            </View>
          </View>
        </View>
      ))}
    </ScrollView>
  );
}

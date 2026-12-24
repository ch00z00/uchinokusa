import { useTranslation } from 'react-i18next';

import { HelpSheet } from '@/components/HelpSheet';

// TODAY-07 長押しアクションの説明（OS のシート。19.4）。今日（TODAY-01）のヘッダーの「ⓘ」から開く
const actions = [
  { key: 'skip', ios: 'forward.end', android: 'skip_next', title: 'today.menu.skip' },
  { key: 'record', ios: 'calendar', android: 'calendar_today', title: 'today.menu.record' },
  { key: 'select', ios: 'checkmark.circle', android: 'check_circle', title: 'today.menu.select' },
  { key: 'open_plant', ios: 'leaf', android: 'potted_plant', title: 'today.menu.open' },
] as const;

export default function TodayHelpScreen() {
  const { t } = useTranslation();
  return (
    <HelpSheet
      lead={t('today.help.lead')}
      items={actions.map((a) => ({
        key: a.key,
        symbol: { ios: a.ios, android: a.android },
        title: t(a.title),
        body: t(`today.help.${a.key}`),
      }))}
    />
  );
}

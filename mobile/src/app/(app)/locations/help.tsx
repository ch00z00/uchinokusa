import { useTranslation } from 'react-i18next';

import { HelpSheet } from '@/components/HelpSheet';

// LOC-03 置き場所でできることの説明（OS のシート）。置き場所の一覧（LOC-01）のヘッダーの「ⓘ」から開く。
// それまで一覧の下にあった説明文を、どの画面で何ができるかに分けて入れた（2026-12-23 にユーザーが指示）
const uses = [
  { key: 'today', ios: 'house', android: 'home' },
  { key: 'plants', ios: 'line.3.horizontal.decrease.circle', android: 'filter_list' },
  { key: 'weather', ios: 'cloud.sun', android: 'partly_cloudy_day' },
] as const;

export default function LocationHelpScreen() {
  const { t } = useTranslation();
  return (
    <HelpSheet
      lead={t('location.help.lead')}
      items={uses.map((u) => ({
        key: u.key,
        symbol: { ios: u.ios, android: u.android },
        title: t(`location.help.${u.key}.title`),
        body: t(`location.help.${u.key}.body`),
      }))}
    />
  );
}

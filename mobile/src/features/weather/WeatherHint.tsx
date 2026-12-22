import { router } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Pressable, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { dismissWeatherHint, isWeatherHintDismissed } from '@/lib/deviceStorage';
import { useTheme } from '@/theme';

/**
 * 地域の市区町村が未設定・見つからないときの、控えめな案内（weather-advice 要件1-8。TODAY-01）。
 * 市区町村を入れる（直す）と天気の提案が出ることを伝え、世帯の設定の地域へ案内する。
 * 閉じたら、その世帯・その状態では二度と出さない（状態が変われば、また出す）。出すかどうかは showsWeatherHint
 */
export function WeatherHint({
  householdId,
  status,
}: {
  householdId: string;
  status: 'region_incomplete' | 'place_not_found';
}) {
  const { t } = useTranslation();
  const theme = useTheme();
  // 読み終えるまでは出さない（閉じた案内が一瞬見えないように）
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    let active = true;
    isWeatherHintDismissed(householdId, status)
      .then((dismissed) => {
        if (active) setVisible(!dismissed);
      })
      .catch(() => {
        if (active) setVisible(true);
      });
    return () => {
      active = false;
    };
  }, [householdId, status]);
  if (!visible) return null;

  const close = () => {
    setVisible(false);
    void dismissWeatherHint(householdId, status).catch(() => undefined);
  };
  return (
    <View
      style={{
        gap: theme.space.md,
        padding: theme.space.lg,
        paddingRight: theme.space.sm,
        borderRadius: theme.radius.lg,
        backgroundColor: theme.color.bg.surface,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
      }}
    >
      <View style={{ flexDirection: 'row', alignItems: 'flex-start', gap: theme.space.sm }}>
        <SymbolView
          name={{ ios: 'cloud.sun', android: 'partly_cloudy_day' }}
          size={theme.size.icon.md}
          tintColor={theme.color.text.secondary}
          style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
        />
        <AppText variant="subheadline" color="secondary" style={{ flex: 1 }}>
          {t(`weather.hint.${status}`)}
        </AppText>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={t('weather.hint.close')}
          onPress={close}
          hitSlop={theme.space.md}
          style={{ paddingHorizontal: theme.space.sm }}
        >
          <SymbolView
            name={{ ios: 'xmark', android: 'close' }}
            size={theme.size.icon.sm}
            tintColor={theme.color.text.secondary}
            style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
          />
        </Pressable>
      </View>
      <View style={{ paddingRight: theme.space.sm, alignItems: 'flex-start' }}>
        <Button
          variant="secondary"
          title={t(status === 'place_not_found' ? 'weather.hint.fixRegion' : 'weather.hint.openRegion')}
          onPress={() => router.push({ pathname: '/households/edit', params: { householdId } })}
        />
      </View>
    </View>
  );
}

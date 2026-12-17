import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { Linking, Platform, Pressable, View } from 'react-native';

import type { components } from '@/api/schema';
import { weatherCondition, type WeatherPalette } from '@/features/weather/weatherCode';
import { formatTime } from '@/lib/formatDate';
import { useTheme, type Theme } from '@/theme';

import { AppText } from './AppText';

// TODO（weather-advice）：湿度（humidityMean）は、バックエンドが TodayWeather に足したら、この拡張を消す
export type TodayWeather = components['schemas']['TodayWeather'] & { humidityMean?: number };

/** 提供元ごとの帰属のリンク（データを表示する場所の近くに置く。Open-Meteo は CC BY 4.0） */
const attributions: Record<string, { text: string; url: string }> = {
  'open-meteo': { text: 'Weather data by Open-Meteo.com', url: 'https://open-meteo.com/' },
};

// 天気コードがわからないときのアイコン
const fallbackSymbol = { ios: 'thermometer.medium', android: 'thermostat' };

/**
 * 配色ごとの、円の地とシンボルの部分ごとの色（foundations.md の 1.5）。
 * 色の順は SF Symbols の palette の層の順（1つ目が雲、2つ目が太陽・雨。雪は結晶だけ、雷雨は雷だけ）
 */
function paletteColors(palette: WeatherPalette | undefined, theme: Theme): { bg: string; colors: string[] } {
  const w = theme.color.weather;
  switch (palette) {
    case 'clear':
      return { bg: w.clear.bg, colors: [w.sun] };
    case 'partlyCloudy':
      return { bg: w.clear.bg, colors: [w.cloud, w.sun] };
    case 'cloudy':
      return { bg: w.cloudy.bg, colors: [w.cloud] };
    case 'rain':
      return { bg: w.rain.bg, colors: [w.rain.cloud, w.rain.drop] };
    case 'snow':
      return { bg: w.snow.bg, colors: [w.snow.flake] };
    case 'thunder':
      return { bg: w.rain.bg, colors: [w.bolt] };
    default:
      return { bg: theme.color.accent.subtle, colors: [theme.color.accent.default] };
  }
}

/**
 * 今日の天気のカード（アプリの層。TODAY-01。weather-advice 要件3）。
 * 左に天気ごとの色の大きめの円とアイコン、1行目に天気（title2）・降水確率、2行目に最高（赤み）と最低（青み）の
 * 気温（title3）と湿度。降水確率・湿度・地名は小さい灰色の文字にして、天気と気温を目立たせる。
 * 古い予報には取得の時刻を添え、下の行の左に地名、右に提供元の帰属のリンクを置く。わからない値は、その部分だけ出さない
 */
export function WeatherCard({ weather }: { weather: TodayWeather }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const condition = weatherCondition(weather.weatherCode);
  const conditionText = condition ? t(`weather.condition.${condition.key}`) : undefined;
  const { bg, colors } = paletteColors(condition?.palette, theme);
  const max = weather.tempMaxC === undefined ? undefined : Math.round(weather.tempMaxC);
  const min = weather.tempMinC === undefined ? undefined : Math.round(weather.tempMinC);
  const precip = weather.precipProbability;
  const humidity = weather.humidityMean === undefined ? undefined : Math.round(weather.humidityMean);
  const fetchedAt = weather.stale ? t('weather.card.fetchedAt', { time: formatTime(weather.fetchedAt) }) : undefined;
  const attribution = attributions[weather.provider];
  const a11y = [
    t('weather.card.a11yTitle'),
    conditionText,
    precip !== undefined ? t('weather.card.a11yPrecip', { value: precip }) : undefined,
    max !== undefined ? t('weather.card.a11yMax', { max }) : undefined,
    min !== undefined ? t('weather.card.a11yMin', { min }) : undefined,
    humidity !== undefined ? t('weather.card.a11yHumidity', { value: humidity }) : undefined,
    weather.label,
    fetchedAt,
  ]
    .filter(Boolean)
    .join(t('weather.card.a11ySeparator'));
  // 天気をひと目で伝えるため、円は大きめ（IconCircle の lg と同じ 56pt）
  const circle = theme.size.icon.xl + theme.space.lg;
  const icon = theme.size.icon.lg;

  return (
    <View
      style={{
        gap: theme.space.xs,
        padding: theme.space.lg,
        borderRadius: theme.radius.lg,
        backgroundColor: theme.color.bg.surface,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
      }}
    >
      <View
        accessible
        accessibilityLabel={a11y}
        style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.lg }}
      >
        <View
          style={{
            width: circle,
            height: circle,
            borderRadius: theme.radius.full,
            backgroundColor: bg,
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          <SymbolView
            name={(condition?.symbol ?? fallbackSymbol) as never}
            size={icon}
            // iOS は部分ごとに色を付ける（palette）。tintColor を渡すと palette が上書きされ、palette は2色以上で
            // ないと効かないため、1色のときは同じ色を2つ渡す（expo-symbols の SymbolView.swift）。Android は1色目だけ
            {...(Platform.OS === 'ios'
              ? { type: 'palette' as const, colors: colors.length > 1 ? colors : [colors[0], colors[0]] }
              : { tintColor: colors[0] })}
            style={{ width: icon, height: icon }}
          />
        </View>
        <View style={{ flex: 1, gap: theme.space.xs }}>
          <View style={{ flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', columnGap: theme.space.md }}>
            {conditionText && <AppText variant="title2">{conditionText}</AppText>}
            {precip !== undefined && (
              <View style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.xs }}>
                <SymbolView
                  name={{ ios: 'umbrella.fill', android: 'umbrella' }}
                  size={theme.size.icon.sm}
                  tintColor={theme.color.text.secondary}
                  style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
                />
                <AppText variant="subheadline" color="secondary">
                  {t('weather.card.precip', { value: precip })}
                </AppText>
              </View>
            )}
          </View>
          {(max !== undefined || min !== undefined || humidity !== undefined) && (
            <View style={{ flexDirection: 'row', alignItems: 'baseline', gap: theme.space.lg }}>
              <Temperature max={max} min={min} />
              {humidity !== undefined && (
                <AppText variant="subheadline" color="secondary">
                  {t('weather.card.humidity', { value: humidity })}
                </AppText>
              )}
            </View>
          )}
          {fetchedAt && (
            <AppText variant="footnote" color="secondary">
              {fetchedAt}
            </AppText>
          )}
        </View>
      </View>
      {/* 下の行：左に地名、右に帰属のリンク。地名は上の読み上げの文に含めたので、ここでは読み上げない */}
      <View
        style={{
          flexDirection: 'row',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: theme.space.sm,
          marginTop: theme.space.sm,
        }}
      >
        <View
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
          style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.xs, flexShrink: 1 }}
        >
          <SymbolView
            name={{ ios: 'mappin.and.ellipse', android: 'location_on' }}
            size={theme.size.icon.sm}
            tintColor={theme.color.text.secondary}
            style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
          />
          <AppText variant="footnote" color="secondary" style={{ flexShrink: 1 }}>
            {weather.label}
          </AppText>
        </View>
        {attribution && (
          <Pressable
            accessibilityRole="link"
            accessibilityLabel={attribution.text}
            hitSlop={theme.space.sm}
            onPress={() => void Linking.openURL(attribution.url)}
          >
            <AppText variant="caption" color="tertiary" style={{ textDecorationLine: 'underline' }}>
              {attribution.text}
            </AppText>
          </Pressable>
        )}
      </View>
    </View>
  );
}

/** 最高気温（`weather/temp-max`）と最低気温（`weather/temp-min`）。片方しかなければ「最高」「最低」を添える */
function Temperature({ max, min }: { max?: number; min?: number }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const maxStyle = { color: theme.color.weather.tempMax };
  const minStyle = { color: theme.color.weather.tempMin };
  if (max !== undefined && min !== undefined) {
    return (
      <View style={{ flexDirection: 'row', alignItems: 'baseline', gap: theme.space.xs }}>
        <AppText variant="title3" style={maxStyle}>
          {t('weather.card.degrees', { value: max })}
        </AppText>
        <AppText color="tertiary">/</AppText>
        <AppText variant="title3" style={minStyle}>
          {t('weather.card.degrees', { value: min })}
        </AppText>
      </View>
    );
  }
  if (max !== undefined) {
    return (
      <AppText variant="title3" style={maxStyle}>
        {t('weather.card.tempMax', { max })}
      </AppText>
    );
  }
  if (min !== undefined) {
    return (
      <AppText variant="title3" style={minStyle}>
        {t('weather.card.tempMin', { min })}
      </AppText>
    );
  }
  return null;
}

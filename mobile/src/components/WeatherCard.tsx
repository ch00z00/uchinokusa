import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { Linking, Platform, Pressable, View } from 'react-native';

import type { components } from '@/api/schema';
import { weatherCondition, type WeatherPalette } from '@/features/weather/weatherCode';
import { formatTime } from '@/lib/formatDate';
import { useTheme, type Theme } from '@/theme';

import { AppText } from './AppText';

export type TodayWeather = components['schemas']['TodayWeather'];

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
function paletteColors(
  palette: WeatherPalette | undefined,
  theme: Theme,
): { bg: string; colors: string[]; card: string } {
  const w = theme.color.weather;
  switch (palette) {
    case 'clear':
      return { bg: w.clear.bg, colors: [w.sun], card: w.card.clear };
    case 'partlyCloudy':
      return { bg: w.clear.bg, colors: [w.cloud, w.sun], card: w.card.clear };
    case 'cloudy':
      return { bg: w.cloudy.bg, colors: [w.cloud], card: w.card.cloudy };
    case 'rain':
      return { bg: w.rain.bg, colors: [w.rain.cloud, w.rain.drop], card: w.card.rain };
    case 'snow':
      return { bg: w.snow.bg, colors: [w.snow.flake], card: w.card.snow };
    case 'thunder':
      return { bg: w.rain.bg, colors: [w.bolt], card: w.card.rain };
    default:
      return { bg: theme.color.accent.subtle, colors: [theme.color.accent.default], card: w.card.cloudy };
  }
}

/** 数字は等幅（Tabular Figures）にして、日によって桁の位置がずれないようにする */
const tabular = { fontVariant: ['tabular-nums' as const] };

/**
 * 今日の天気のカード（アプリの層。TODAY-01。weather-advice 要件3）。上下2段。
 * 上段：左に天気ごとの色の円（72pt）とアイコン、右に最高気温（40pt Bold、`weather/temp-max`）と最低気温
 * （26pt Semibold、`weather/temp-min`）、気温の右に降水確率と湿度を縦に並べる（17pt Medium）。天気の名前はアイコンで示すので
 * 文字では出さない（読み上げには含める）。古い予報には取得の時刻を添える。
 * 下段：区切り線の下に、左に地名、右に提供元の帰属のリンク。わからない値は、その部分だけ出さない（2026-12-17 にユーザーが指示）
 */
export function WeatherCard({ weather }: { weather: TodayWeather }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const condition = weatherCondition(weather.weatherCode);
  const conditionText = condition ? t(`weather.condition.${condition.key}`) : undefined;
  const { bg, colors, card } = paletteColors(condition?.palette, theme);
  const max = weather.tempMaxC === undefined ? undefined : Math.round(weather.tempMaxC);
  const min = weather.tempMinC === undefined ? undefined : Math.round(weather.tempMinC);
  const precip = weather.precipProbability;
  const humidity = weather.humidityMean === undefined ? undefined : Math.round(weather.humidityMean);
  const fetchedAt = weather.stale ? t('weather.card.fetchedAt', { time: formatTime(weather.fetchedAt) }) : undefined;
  const attribution = attributions[weather.provider];
  // 読み上げは、見た目の順（気温 → 降水確率・湿度 → 地名）に、天気の名前を先頭に足す
  const a11y = [
    t('weather.card.a11yTitle'),
    conditionText,
    max !== undefined ? t('weather.card.a11yMax', { max }) : undefined,
    min !== undefined ? t('weather.card.a11yMin', { min }) : undefined,
    precip !== undefined ? t('weather.card.a11yPrecip', { value: precip }) : undefined,
    humidity !== undefined ? t('weather.card.a11yHumidity', { value: humidity }) : undefined,
    weather.label,
    fetchedAt,
  ]
    .filter(Boolean)
    .join(t('weather.card.a11ySeparator'));
  // 天気をアイコンだけで伝えるので、円は大きめ（72pt = icon/xl + space/lg × 2）。シンボルは円の半分（36pt）
  const circle = theme.size.icon.xl + theme.space.lg * 2;
  const icon = circle / 2;
  const metric = { fontWeight: '500' as const, ...tabular };

  return (
    // ホームの先頭にいつもあるカードなので、ほかのカード（`bg/surface` に枠）と区別する：
    // 地を天気ごとの淡い色（`weather/card/*`）にし、枠をなくして、角を大きく丸める（2026-12-20 にユーザーが指示）
    <View
      testID="weather-card"
      style={{
        paddingHorizontal: theme.space.lg,
        paddingTop: theme.space.lg,
        paddingBottom: theme.space.md,
        borderRadius: theme.radius.xl,
        backgroundColor: card,
      }}
    >
      {/* 上段：天気 */}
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
            // 淡い地の上で円が埋もれないよう、地の明るい色の縁を付ける
            borderWidth: theme.borderWidth.thick,
            borderColor: theme.color.bg.surface,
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
        <View style={{ flex: 1, gap: theme.space.sm }}>
          {/* 気温の右に、降水確率と湿度を縦に並べて右端にそろえる。幅が足りなければ、気温の下に回り込む */}
          <View style={{ flexDirection: 'row', flexWrap: 'wrap', alignItems: 'center', gap: theme.space.lg }}>
            <Temperature max={max} min={min} />
            {(precip !== undefined || humidity !== undefined) && (
              // カードの右端に置き、行の右端もそろえる（2026-12-17・12-18 にユーザーが指示）
              <View style={{ gap: theme.space.xs, marginLeft: 'auto', alignItems: 'flex-end' }}>
                {precip !== undefined && (
                  <View style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.xs }}>
                    <SymbolView
                      name={{ ios: 'umbrella.fill', android: 'umbrella' }}
                      size={theme.size.icon.sm}
                      tintColor={theme.color.text.secondary}
                      style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
                    />
                    {/* 降水確率と湿度の値は、同じ文字色にそろえる（2026-12-18 にユーザーが指示） */}
                    <AppText style={metric}>{t('weather.card.precip', { value: precip })}</AppText>
                  </View>
                )}
                {humidity !== undefined && (
                  <View style={{ flexDirection: 'row', alignItems: 'baseline', gap: theme.space.xs }}>
                    <AppText variant="subheadline" color="secondary">
                      {t('weather.card.humidityLabel')}
                    </AppText>
                    <AppText style={metric}>{t('weather.card.precip', { value: humidity })}</AppText>
                  </View>
                )}
              </View>
            )}
          </View>
          {fetchedAt && (
            <AppText variant="footnote" color="secondary">
              {fetchedAt}
            </AppText>
          )}
        </View>
      </View>
      {/* 区切り線と下段：地名と帰属（メタ情報）。地名は上の読み上げの文に含めたので、ここでは読み上げない */}
      <View
        style={{
          height: theme.borderWidth.hairline,
          // 淡い地の上の区切り線は、地の明るい色にする（ベージュの線は青い地で浮くため）
          backgroundColor: theme.color.bg.surface,
          marginTop: theme.space.lg,
          marginBottom: theme.space.sm,
        }}
      />
      <View
        style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: theme.space.sm }}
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
            <AppText variant="caption" color="secondary" style={{ textDecorationLine: 'underline' }}>
              {attribution.text}
            </AppText>
          </Pressable>
        )}
      </View>
    </View>
  );
}

/**
 * 最高気温（40pt Bold、`weather/temp-max`）と最低気温（26pt Semibold、`weather/temp-min`）を「/」でつなぐ。
 * 文字の段（text/*）より大きい、このカードだけの大きさ（foundations.md の 5章の WeatherCard）。
 * 片方しかなければ「最高」「最低」を添える
 */
function Temperature({ max, min }: { max?: number; min?: number }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const maxStyle = { color: theme.color.weather.tempMax, fontSize: 40, lineHeight: 46, ...tabular };
  const minStyle = {
    color: theme.color.weather.tempMin,
    fontSize: 26,
    lineHeight: 31,
    fontWeight: '600' as const,
    ...tabular,
  };
  if (max !== undefined && min !== undefined) {
    return (
      <View style={{ flexDirection: 'row', alignItems: 'baseline', gap: theme.space.xs }}>
        <AppText variant="largeTitle" style={maxStyle}>
          {t('weather.card.degrees', { value: max })}
        </AppText>
        <AppText variant="title2" color="tertiary" style={{ fontSize: 26, lineHeight: 31, fontWeight: '400' }}>
          /
        </AppText>
        <AppText variant="title2" style={minStyle}>
          {t('weather.card.degrees', { value: min })}
        </AppText>
      </View>
    );
  }
  // 片方しかないときは、「最高」「最低」を小さい見出しにして、数字だけを大きく出す
  if (max !== undefined || min !== undefined) {
    const onlyMax = max !== undefined;
    return (
      <View style={{ flexDirection: 'row', alignItems: 'baseline', gap: theme.space.sm }}>
        <AppText variant="subheadline" color="secondary">
          {t(onlyMax ? 'weather.card.maxLabel' : 'weather.card.minLabel')}
        </AppText>
        <AppText variant={onlyMax ? 'largeTitle' : 'title2'} style={onlyMax ? maxStyle : minStyle}>
          {t('weather.card.degrees', { value: onlyMax ? max : min })}
        </AppText>
      </View>
    );
  }
  return null;
}

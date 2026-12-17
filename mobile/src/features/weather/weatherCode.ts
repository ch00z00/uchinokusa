/** 天気の文言のキー（`weather.condition.*`） */
export type WeatherConditionKey =
  | 'clear'
  | 'mainlyClear'
  | 'partlyCloudy'
  | 'cloudy'
  | 'fog'
  | 'drizzle'
  | 'rain'
  | 'heavyRain'
  | 'snow'
  | 'showers'
  | 'snowShowers'
  | 'thunder';

/** アイコンの配色（円の地とシンボルの色の組。foundations.md の 1.5） */
export type WeatherPalette = 'clear' | 'partlyCloudy' | 'cloudy' | 'rain' | 'snow' | 'thunder';

export type WeatherCondition = {
  key: WeatherConditionKey;
  palette: WeatherPalette;
  /** iOS は SF Symbols、Android は Material Symbols の名前 */
  symbol: { ios: string; android: string };
};

const conditions: Record<WeatherConditionKey, Omit<WeatherCondition, 'key'>> = {
  clear: { palette: 'clear', symbol: { ios: 'sun.max.fill', android: 'sunny' } },
  mainlyClear: { palette: 'clear', symbol: { ios: 'sun.max.fill', android: 'sunny' } },
  partlyCloudy: { palette: 'partlyCloudy', symbol: { ios: 'cloud.sun.fill', android: 'partly_cloudy_day' } },
  cloudy: { palette: 'cloudy', symbol: { ios: 'cloud.fill', android: 'cloud' } },
  fog: { palette: 'cloudy', symbol: { ios: 'cloud.fog.fill', android: 'foggy' } },
  drizzle: { palette: 'rain', symbol: { ios: 'cloud.drizzle.fill', android: 'rainy_light' } },
  rain: { palette: 'rain', symbol: { ios: 'cloud.rain.fill', android: 'rainy' } },
  heavyRain: { palette: 'rain', symbol: { ios: 'cloud.heavyrain.fill', android: 'rainy_heavy' } },
  snow: { palette: 'snow', symbol: { ios: 'snowflake', android: 'ac_unit' } },
  showers: { palette: 'rain', symbol: { ios: 'cloud.rain.fill', android: 'rainy' } },
  snowShowers: { palette: 'snow', symbol: { ios: 'snowflake', android: 'ac_unit' } },
  thunder: { palette: 'thunder', symbol: { ios: 'bolt.fill', android: 'thunderstorm' } },
};

// WMO の天気コード（Open-Meteo の「WMO Weather interpretation codes」）。凍る霧雨・凍る雨は、霧雨・雨にまとめる
const codeToKey: Record<number, WeatherConditionKey> = {
  0: 'clear',
  1: 'mainlyClear',
  2: 'partlyCloudy',
  3: 'cloudy',
  45: 'fog',
  48: 'fog',
  51: 'drizzle',
  53: 'drizzle',
  55: 'drizzle',
  56: 'drizzle',
  57: 'drizzle',
  61: 'rain',
  63: 'rain',
  65: 'heavyRain',
  66: 'rain',
  67: 'heavyRain',
  71: 'snow',
  73: 'snow',
  75: 'snow',
  77: 'snow',
  80: 'showers',
  81: 'showers',
  82: 'showers',
  85: 'snowShowers',
  86: 'snowShowers',
  95: 'thunder',
  96: 'thunder',
  99: 'thunder',
};

/**
 * WMO の天気コードを、天気の文言のキーとアイコンにする（weather-advice 要件3-1）。
 * 知らないコードと、コードがないときは undefined（文言とアイコンを出さない）
 */
export function weatherCondition(code: number | undefined): WeatherCondition | undefined {
  if (code === undefined) return undefined;
  const key = codeToKey[code];
  return key ? { key, ...conditions[key] } : undefined;
}

import { weatherCondition } from '../weatherCode';

describe('weatherCondition（WMO の天気コード → 文言のキーとアイコン）', () => {
  it.each([
    [0, 'clear'],
    [1, 'mainlyClear'],
    [2, 'partlyCloudy'],
    [3, 'cloudy'],
    [45, 'fog'],
    [48, 'fog'],
    [51, 'drizzle'],
    [57, 'drizzle'],
    [61, 'rain'],
    [63, 'rain'],
    [65, 'heavyRain'],
    [67, 'heavyRain'],
    [71, 'snow'],
    [77, 'snow'],
    [80, 'showers'],
    [82, 'showers'],
    [85, 'snowShowers'],
    [86, 'snowShowers'],
    [95, 'thunder'],
    [99, 'thunder'],
  ])('%i は %s', (code, key) => {
    expect(weatherCondition(code)?.key).toBe(key);
  });

  it('アイコンは iOS と Android の両方の名前を持つ', () => {
    const condition = weatherCondition(61);
    expect(condition?.symbol.ios).toBe('cloud.rain.fill');
    expect(condition?.symbol.android).toBeTruthy();
  });

  it.each([
    [0, 'clear'],
    [2, 'partlyCloudy'],
    [3, 'cloudy'],
    [45, 'cloudy'],
    [61, 'rain'],
    [80, 'rain'],
    [71, 'snow'],
    [95, 'thunder'],
  ])('%i の配色は %s', (code, palette) => {
    expect(weatherCondition(code)?.palette).toBe(palette);
  });

  it('雪は、雨・くもりと見分けやすいよう雪の結晶にし、雷雨は大きな雷にする（雲つきの雷は、雷が小さく描かれるため）', () => {
    expect(weatherCondition(71)?.symbol.ios).toBe('snowflake');
    expect(weatherCondition(85)?.symbol.ios).toBe('snowflake');
    expect(weatherCondition(95)?.symbol.ios).toBe('bolt.fill');
  });

  it('知らないコードと、コードがないときは undefined（天気の文言とアイコンを出さない）', () => {
    expect(weatherCondition(4)).toBeUndefined();
    expect(weatherCondition(100)).toBeUndefined();
    expect(weatherCondition(undefined)).toBeUndefined();
  });
});

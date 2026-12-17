import { fireEvent, render, screen } from '@testing-library/react-native';
import { Linking } from 'react-native';

import '@/i18n';
import { WeatherCard, type TodayWeather } from '@/components/WeatherCard';

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));

const weather = (overrides: Partial<TodayWeather> = {}): TodayWeather => ({
  label: '東京都 世田谷区',
  date: '2026-12-16',
  weatherCode: 0,
  tempMaxC: 12.4,
  tempMinC: 2.6,
  precipProbability: 20,
  fetchedAt: '2026-12-16T03:30:00Z',
  stale: false,
  provider: 'open-meteo',
  ...overrides,
});

describe('WeatherCard（今日の天気。TODAY-01）', () => {
  it('天気・地名・最高と最低の気温（四捨五入）・降水確率を出す', async () => {
    await render(<WeatherCard weather={weather()} />);
    expect(screen.getByText('快晴')).toBeOnTheScreen();
    expect(screen.getByText('東京都 世田谷区', { includeHiddenElements: true })).toBeOnTheScreen();
    expect(screen.getByText('12°')).toBeOnTheScreen();
    expect(screen.getByText('3°')).toBeOnTheScreen();
    expect(screen.getByText('20%')).toBeOnTheScreen();
  });

  it('最高気温と最低気温は、それぞれの色で出す', async () => {
    await render(<WeatherCard weather={weather()} />);
    expect(screen.getByText('12°')).toHaveStyle({ color: '#B9400F' });
    expect(screen.getByText('3°')).toHaveStyle({ color: '#2E6DA4' });
  });

  it('湿度があれば、「湿度 65%」と出す。なければ出さない', async () => {
    await render(<WeatherCard weather={weather({ humidityMean: 65 })} />);
    expect(screen.getByText('湿度 65%')).toBeOnTheScreen();

    await render(<WeatherCard weather={weather()} />);
    expect(screen.queryByText(/^湿度/)).toBeNull();
  });

  it('読み上げでは、天気をまとめて1つの文で伝える', async () => {
    await render(<WeatherCard weather={weather()} />);
    expect(
      screen.getByLabelText('今日の天気、快晴、降水確率20パーセント、最高12度、最低3度、東京都 世田谷区'),
    ).toBeOnTheScreen();
  });

  it('古い予報には、取得した時刻を添える。新しければ添えない', async () => {
    await render(<WeatherCard weather={weather({ stale: true })} />);
    expect(screen.getByText(/時点$/)).toBeOnTheScreen();

    await render(<WeatherCard weather={weather()} />);
    expect(screen.queryByText(/時点$/)).toBeNull();
  });

  it('わからない値は、その部分だけ出さない', async () => {
    await render(
      <WeatherCard weather={weather({ weatherCode: undefined, tempMinC: undefined, precipProbability: undefined })} />,
    );
    expect(screen.queryByText('快晴')).toBeNull();
    expect(screen.getByText('最高 12°')).toBeOnTheScreen();
    expect(screen.queryByText(/%$/)).toBeNull();
    expect(screen.queryByText('3°')).toBeNull();
    expect(screen.getByText('東京都 世田谷区', { includeHiddenElements: true })).toBeOnTheScreen();
  });

  it('Open-Meteo の予報には、帰属のリンクを置き、押すと Open-Meteo のサイトを開く', async () => {
    const open = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined);
    await render(<WeatherCard weather={weather()} />);
    await fireEvent.press(screen.getByRole('link', { name: 'Weather data by Open-Meteo.com' }));
    expect(open).toHaveBeenCalledWith('https://open-meteo.com/');
  });

  it('知らない提供元には、帰属のリンクを出さない', async () => {
    await render(<WeatherCard weather={weather({ provider: 'unknown' })} />);
    expect(screen.queryByRole('link')).toBeNull();
  });
});

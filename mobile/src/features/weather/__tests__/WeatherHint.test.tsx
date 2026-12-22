import { fireEvent, render, screen } from '@testing-library/react-native';
import { router } from 'expo-router';

import '@/i18n';
import { WeatherHint } from '@/features/weather/WeatherHint';

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));
jest.mock('expo-router', () => ({ router: { push: jest.fn() } }));
jest.mock('@/lib/deviceStorage', () => ({
  isWeatherHintDismissed: jest.fn().mockResolvedValue(false),
  dismissWeatherHint: jest.fn().mockResolvedValue(undefined),
}));

describe('地域の案内（TODAY-01。weather-advice 要件1-8）', () => {
  it('「地域を入れる」で、タブの外のモーダルの世帯の編集を、その世帯を指定して開く（保存して閉じると、開いたタブに戻る）', async () => {
    await render(<WeatherHint householdId="H1" status="region_incomplete" />);
    await fireEvent.press(await screen.findByRole('button', { name: '地域を入れる' }));
    expect(router.push).toHaveBeenCalledWith({ pathname: '/households/edit', params: { householdId: 'H1' } });
  });
});

import { fireEvent, render, screen } from '@testing-library/react-native';
import { Linking } from 'react-native';

import '@/i18n';
import CreditsScreen from '@/app/(app)/(tabs)/settings/credits';

jest.mock('expo-symbols', () => ({ SymbolView: () => null }));
jest.mock(
  'react-native-safe-area-context',
  () => jest.requireActual('react-native-safe-area-context/jest/mock').default,
);

describe('データの提供元（SET-06。weather-advice 要件3-4）', () => {
  it('天気（Open-Meteo）と地名（GeoNames）の帰属を出し、押すとそれぞれのサイトを開く', async () => {
    const open = jest.spyOn(Linking, 'openURL').mockResolvedValue(undefined);
    await render(<CreditsScreen />);
    expect(screen.getByText('Weather data by Open-Meteo.com')).toBeOnTheScreen();
    expect(screen.getByText('Location data based on GeoNames')).toBeOnTheScreen();

    await fireEvent.press(screen.getByRole('link', { name: /Open-Meteo/ }));
    expect(open).toHaveBeenLastCalledWith('https://open-meteo.com/');
    await fireEvent.press(screen.getByRole('link', { name: /GeoNames/ }));
    expect(open).toHaveBeenLastCalledWith('https://www.geonames.org/');
  });
});

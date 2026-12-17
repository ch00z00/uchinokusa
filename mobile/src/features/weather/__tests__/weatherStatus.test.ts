import i18n from '@/i18n';
import { weatherStatusText } from '../weatherStatus';

const t = i18n.t.bind(i18n);

describe('weatherStatusText（世帯の地域の行の、天気の状態。HH-01。weather-advice 要件1）', () => {
  it.each([
    ['active', 'この地域の天気にあわせて提案します'],
    ['pending', '天気の準備をしています。しばらくすると、天気にあわせた提案が出ます'],
    ['place_not_found', 'この地域の天気が見つかりません。市区町村の書き方を確かめてください'],
    ['region_incomplete', '市区町村を入れると、天気にあわせた提案が出ます'],
  ])('%s', (status, text) => {
    expect(weatherStatusText(status, t)).toBe(text);
  });

  it('知らない状態と、状態がないときは出さない（値は今後も追加されうる）', () => {
    expect(weatherStatusText('something_new', t)).toBeUndefined();
    expect(weatherStatusText(undefined, t)).toBeUndefined();
  });
});

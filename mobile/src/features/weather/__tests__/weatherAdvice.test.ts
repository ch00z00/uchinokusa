import i18n from '@/i18n';
import type { Suggestion } from '@/features/suggestion/suggestionText';
import { todaySuggestionText } from '@/features/suggestion/suggestionText';
import type { TodayItem } from '@/features/today/todayList';

import { isWeatherSuggestion, showsWeatherHint, skipReasonFor, weatherAdviceText } from '../weatherAdvice';

const t = i18n.t.bind(i18n);

const suggestion = (over: Partial<Suggestion>): Suggestion => ({
  id: 's1',
  providerId: 'weather.v1',
  kind: 'do',
  action: 'info',
  messageKey: 'weather.heat_outdoor',
  messageParams: {},
  reasonKey: 'weather.heat_outdoor.reason',
  reasonParams: { tempMaxC: 36.4, thresholdC: 35 },
  validFrom: '2026-12-18',
  status: 'pending',
  ...over,
});

const item = (suggestions: Suggestion[]): TodayItem =>
  ({
    task: { id: 't1', kind: 'watering' },
    plant: { id: 'p1', name: 'オリーブ' },
    overdueDays: 0,
    suggestions,
  }) as unknown as TodayItem;

describe('weatherAdviceText（天気の助言の文。weather-advice 要件7-4・8-4・9-6）', () => {
  it('暑さ：植物の名前を本文に、予報の最高気温としきい値を理由に入れる', () => {
    expect(weatherAdviceText(suggestion({}), t, 'オリーブ')).toMatchObject({
      message: 'オリーブを日陰に移しましょう',
      reason: '今日の最高気温は36.4℃の予報です。35℃を超える暑さでは、鉢植えが傷みやすくなります',
    });
  });

  it('風：予報の最大の風速を理由に入れる', () => {
    const wind = suggestion({
      messageKey: 'weather.wind_outdoor',
      reasonKey: 'weather.wind_outdoor.reason',
      reasonParams: { windMaxMS: 15.24, thresholdMS: 15 },
    });
    expect(weatherAdviceText(wind, t, 'オリーブ')).toMatchObject({
      message: 'オリーブを風の当たらない場所へ移しましょう',
      reason: '今日は最大で風速15.2m/sの予報です。強い風で鉢が倒れることがあります',
    });
  });

  it('知らない規則は、一般的な文にする（規則はあとから増える）', () => {
    const unknown = suggestion({ messageKey: 'weather.something_new', reasonKey: 'weather.something_new.reason' });
    expect(weatherAdviceText(unknown, t, 'オリーブ')).toMatchObject({
      message: 'オリーブに、天気にあわせた提案があります',
      reason: '今日の天気の予報にもとづく提案です',
    });
  });

  it('理由の値が欠けていたら、一般的な理由にする（{{…}} を見せない）', () => {
    const missing = suggestion({ reasonParams: {} });
    expect(weatherAdviceText(missing, t, 'オリーブ').reason).toBe('今日の天気の予報にもとづく提案です');
  });
});

describe('todaySuggestionText（タスクのカードの、天気の助言）', () => {
  it('「今日は不要」の天気の助言は、本文と理由を出す', () => {
    const rain = suggestion({
      kind: 'avoid',
      action: 'skip_today',
      taskId: 't1',
      messageKey: 'weather.rain_skip_watering',
      reasonKey: 'weather.rain_skip_watering.reason',
      reasonParams: { precipMm: 12, thresholdMm: 5 },
    });
    expect(todaySuggestionText(rain, t)).toBe('今日の水やりは不要です。今日は12mmの雨の予報です');
  });

  it('知らない天気の助言は、これまでどおり種類ごとの一般的な文にする', () => {
    expect(todaySuggestionText(suggestion({ kind: 'avoid', messageKey: 'weather.x' }), t)).toBe(
      '今日はやらない方がよさそうです',
    );
  });
});

describe('isWeatherSuggestion', () => {
  it('天気の助言のプロバイダかで見分ける', () => {
    expect(isWeatherSuggestion(suggestion({}))).toBe(true);
    expect(isWeatherSuggestion(suggestion({ providerId: 'repotting.v1' }))).toBe(false);
  });
});

describe('skipReasonFor（スキップの理由の初期値。要件7-5）', () => {
  it('天気の「今日は不要」の助言があれば「天気が悪い」', () => {
    expect(skipReasonFor(item([suggestion({ kind: 'avoid', taskId: 't1' })]))).toBe('bad_weather');
  });

  it('天気でない助言や、条件つきの天気の助言なら、初期値はない', () => {
    expect(skipReasonFor(item([suggestion({ kind: 'avoid', providerId: 'repotting.v1' })]))).toBe('');
    expect(skipReasonFor(item([suggestion({ kind: 'conditional' })]))).toBe('');
    expect(skipReasonFor(item([]))).toBe('');
  });
});

describe('showsWeatherHint（地域が足りないときの案内。要件1-8）', () => {
  it('オーナーに、市区町村が未設定・見つからないときだけ出す', () => {
    expect(showsWeatherHint('region_incomplete', 'owner')).toBe(true);
    expect(showsWeatherHint('place_not_found', 'owner')).toBe(true);
    expect(showsWeatherHint('active', 'owner')).toBe(false);
    expect(showsWeatherHint('pending', 'owner')).toBe(false);
  });

  it('地域を直せない編集者・閲覧者には出さない', () => {
    expect(showsWeatherHint('region_incomplete', 'editor')).toBe(false);
    expect(showsWeatherHint('place_not_found', 'viewer')).toBe(false);
  });
});

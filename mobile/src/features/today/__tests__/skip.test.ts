import { emptySkipForm, toSkipRequest, validateSkip } from '../skip';

const tomorrow = '2026-11-24';

describe('validateSkip', () => {
  it('初期値は理由なし・確認日は明日で、そのまま送れる', () => {
    expect(validateSkip(emptySkipForm(tomorrow), tomorrow)).toEqual({});
  });

  it('確認日は明日以降', () => {
    expect(validateSkip({ ...emptySkipForm(tomorrow), recheckOn: '2026-11-23' }, tomorrow)).toEqual({
      recheckOn: 'past',
    });
  });
});

describe('toSkipRequest', () => {
  it('理由がなければ送らない。自由入力は送らない（「その他」でも理由のコードだけ）', () => {
    expect(toSkipRequest(emptySkipForm(tomorrow), 3)).toEqual({ cycleSeq: 3, recheckOn: tomorrow });
    expect(toSkipRequest({ reason: 'soil_wet', recheckOn: tomorrow }, 3)).toEqual({
      cycleSeq: 3,
      reason: 'soil_wet',
      recheckOn: tomorrow,
    });
    expect(toSkipRequest({ reason: 'other', recheckOn: '2026-11-30' }, 3)).toEqual({
      cycleSeq: 3,
      reason: 'other',
      recheckOn: '2026-11-30',
    });
  });
});

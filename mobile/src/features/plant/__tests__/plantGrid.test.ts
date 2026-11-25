import { padGrid } from '../plantGrid';

describe('padGrid', () => {
  it('列で割り切れなければ、残りを空きで埋める', () => {
    expect(padGrid([1, 2, 3], 2)).toEqual([1, 2, 3, null]);
    expect(padGrid([1, 2], 2)).toEqual([1, 2]);
    expect(padGrid([], 2)).toEqual([]);
  });
});

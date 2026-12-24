import { padGrid, plantGridCellWidth } from '../plantGrid';

describe('padGrid', () => {
  it('列で割り切れなければ、残りを空きで埋める', () => {
    expect(padGrid([1, 2, 3], 2)).toEqual([1, 2, 3, null]);
    expect(padGrid([1, 2], 2)).toEqual([1, 2]);
    expect(padGrid([], 2)).toEqual([]);
  });
});

describe('plantGridCellWidth（どのマスも同じ幅にする）', () => {
  it('画面の幅から左右の余白とマスの間を引き、2列で割る（402pt の画面、余白 16、間 8 なら 181pt）', () => {
    expect(plantGridCellWidth(402, 16, 8)).toBe(181);
  });
});

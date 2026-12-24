/** グリッドの列の数（19.4） */
export const plantGridColumns = 2;

/**
 * グリッドの行を埋めるための空きの枠を足す。数が列で割り切れないとき、最後のカードが横に広がらないように、
 * 残りを空きで埋める（FlatList の numColumns は、最後の行の項目を flex で広げるため）
 */
export function padGrid<T>(items: readonly T[], columns: number): (T | null)[] {
  const rest = items.length % columns;
  return rest === 0 ? [...items] : [...items, ...Array<null>(columns - rest).fill(null)];
}

/**
 * グリッドの1マスの幅。画面の幅から、左右の余白（space/lg）とマスの間（space/sm）を引いて、列の数で割る。
 * flex で幅を分けると、最後の行のカードだけ大きくなることがあったので、すべてのマスに同じ幅を渡す（2026-12-22）
 */
export function plantGridCellWidth(screenWidth: number, sideSpace: number, gap: number): number {
  return (screenWidth - sideSpace * 2 - gap * (plantGridColumns - 1)) / plantGridColumns;
}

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

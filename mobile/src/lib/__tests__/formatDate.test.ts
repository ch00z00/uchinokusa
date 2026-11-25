import { daysBetween, parseDay } from '../formatDate';

describe('parseDay', () => {
  it('YYYY-MM-DD を、端末のタイムゾーンのその日の0時にする（UTC として読んで日がずれないように）', () => {
    const d = parseDay('2026-11-26');
    expect([d.getFullYear(), d.getMonth() + 1, d.getDate(), d.getHours()]).toEqual([2026, 11, 26, 0]);
  });
});

describe('daysBetween', () => {
  it('2つの日付（YYYY-MM-DD）の日数の差。月・年をまたいでも数える', () => {
    expect(daysBetween('2026-11-23', '2026-11-25')).toBe(2);
    expect(daysBetween('2026-11-25', '2026-11-25')).toBe(0);
    expect(daysBetween('2025-12-31', '2026-01-02')).toBe(2);
    expect(daysBetween('2026-11-26', '2026-11-25')).toBe(-1);
  });
});

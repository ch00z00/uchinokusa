import '@/i18n';
import { daysBetween, formatMonthDay, formatWeekday, parseDay } from '../formatDate';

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

describe('formatMonthDay・formatWeekday（ホームの見出しの日付と、その下の曜日）', () => {
  it('日付は曜日なし、曜日は「〇曜日」で出す', () => {
    expect(formatMonthDay('2026-12-18')).toBe('12月18日');
    expect(formatWeekday('2026-12-18')).toBe('金曜日');
  });
});

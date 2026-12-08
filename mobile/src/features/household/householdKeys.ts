/**
 * 世帯のデータの TanStack Query のキー。API の通信や認証を読み込まずに使えるよう、
 * useHouseholds.ts から分けてある（リアルタイム同期のキャッシュの処理とそのテストで使う）
 */
export const householdKeys = {
  all: ['households'] as const,
  members: (householdId: string) => ['households', householdId, 'members'] as const,
};

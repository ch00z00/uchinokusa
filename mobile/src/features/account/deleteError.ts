import type { components } from '@/api/schema';
import { ApiError } from '@/api/errors';

// アカウントの削除の失敗の分け方（19.2）。認証の処理（端末の保存領域を使う）と分け、テストで読み込めるようにする

export type HouseholdSummary = components['schemas']['HouseholdSummary'];

export type DeleteError =
  /** ほかにメンバーのいる世帯の唯一のオーナー。先にオーナー権限を移す（要件1-7） */
  | { kind: 'owner_transfer_required'; households: HouseholdSummary[] }
  /** Apple の認可コードがない・期限切れ。もう一度押して、再認証し直す */
  | { kind: 'apple_reauth' }
  | { kind: 'other'; error: unknown };

/** アカウントの削除（DELETE /me）の失敗を、画面の出し分けに分ける */
export function classifyDeleteError(error: unknown): DeleteError {
  if (error instanceof ApiError) {
    if (error.code === 'owner_transfer_required') {
      const body = error.body as { households?: unknown } | undefined;
      const households = Array.isArray(body?.households) ? (body.households as HouseholdSummary[]) : [];
      return { kind: 'owner_transfer_required', households };
    }
    if (error.fields.appleAuthorizationCode !== undefined) return { kind: 'apple_reauth' };
  }
  return { kind: 'other', error };
}

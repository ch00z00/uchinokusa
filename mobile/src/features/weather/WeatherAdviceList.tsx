import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import type { components } from '@/api/schema';
import { errorMessageKey } from '@/api/errorMessage';
import { Button } from '@/components/Button';
import { SuggestionCard } from '@/components/SuggestionCard';
import { useToast } from '@/components/Toast';
import { useAcceptSuggestion, useDismissSuggestion } from '@/features/suggestion/useSuggestions';
import { useTheme } from '@/theme';

import { weatherAdviceText } from './weatherAdvice';

type PlantAdvice = components['schemas']['PlantAdvice'];

/**
 * タスクに結びつかない天気の提案（weather-advice 要件7-4。TODAY-01 の「提案」のタブ）。
 * 対象の植物の名前を入れた SuggestionCard を並べる。
 * 編集者以上は「やった」（採用として記録する。weather-advice 要件9-1 のユーザーの対応）と「見送る」を押せる。
 * どちらも、押すとその提案は今日の一覧から消える。
 * 「参考になった」のような、行動とは別の評価は、API にないため置いていない（2026-12-20 のユーザーの案。HANDOFF-mobile.md のバックエンドへの依頼の 8）
 */
export function WeatherAdviceList({
  householdId,
  advice,
  canEdit,
}: {
  householdId: string;
  advice: readonly PlantAdvice[];
  canEdit: boolean;
}) {
  const { t } = useTranslation();
  const theme = useTheme();
  const toast = useToast();
  const queryClient = useQueryClient();
  const accept = useAcceptSuggestion(householdId);
  const dismiss = useDismissSuggestion(householdId);
  if (advice.length === 0) return null;
  const busy = accept.isPending || dismiss.isPending;

  const respond = async (run: () => Promise<unknown>, done: string) => {
    try {
      await run();
      toast.show(done);
      // 今日やること一覧を取り直す（対応した提案は plantAdvice から消える）
      await queryClient.invalidateQueries({ queryKey: ['households', householdId, 'today'] });
    } catch (error) {
      toast.show(t(errorMessageKey(error)));
    }
  };
  return (
    <View style={{ gap: theme.space.md }}>
      {advice.map(({ plantName, suggestion }) => {
        const { message, reason } = weatherAdviceText(suggestion, t, plantName);
        return (
          <SuggestionCard key={suggestion.id} kind={suggestion.kind} message={message} reason={reason}>
            {canEdit && (
              // ラベルが短いので、2つを横に並べる。主の「やった」を先（植え替えの提案の「採用」と同じ順）
              <View style={{ flexDirection: 'row', gap: theme.space.sm }}>
                <View style={{ flex: 1 }}>
                  <Button
                    title={t('weather.advice.done')}
                    accessibilityHint={message}
                    disabled={busy}
                    loading={accept.isPending && accept.variables?.suggestionId === suggestion.id}
                    onPress={() =>
                      void respond(
                        () => accept.mutateAsync({ suggestionId: suggestion.id }),
                        t('weather.advice.recorded'),
                      )
                    }
                  />
                </View>
                <View style={{ flex: 1 }}>
                  <Button
                    variant="secondary"
                    title={t('weather.advice.dismiss')}
                    accessibilityHint={message}
                    disabled={busy}
                    loading={dismiss.isPending && dismiss.variables === suggestion.id}
                    onPress={() =>
                      void respond(() => dismiss.mutateAsync(suggestion.id), t('weather.advice.dismissed'))
                    }
                  />
                </View>
              </View>
            )}
          </SuggestionCard>
        );
      })}
    </View>
  );
}

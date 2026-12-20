import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { View } from 'react-native';

import type { components } from '@/api/schema';
import { errorMessageKey } from '@/api/errorMessage';
import { Button } from '@/components/Button';
import { SuggestionCard } from '@/components/SuggestionCard';
import { useToast } from '@/components/Toast';
import { useDismissSuggestion } from '@/features/suggestion/useSuggestions';
import { useTheme } from '@/theme';

import { weatherAdviceText } from './weatherAdvice';

type PlantAdvice = components['schemas']['PlantAdvice'];

/**
 * タスクに結びつかない天気の提案（weather-advice 要件7-4。TODAY-01 の「提案」のタブ）。
 * 対象の植物の名前を入れた SuggestionCard を並べる。編集者以上は見送れる（見送ると、その日は出ない）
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
  const dismiss = useDismissSuggestion(householdId);
  if (advice.length === 0) return null;

  const onDismiss = async (suggestionId: string) => {
    try {
      await dismiss.mutateAsync(suggestionId);
      toast.show(t('weather.advice.dismissed'));
      // 今日やること一覧を取り直す（plantAdvice から消える）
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
              <Button
                variant="secondary"
                title={t('weather.advice.dismiss')}
                accessibilityHint={message}
                loading={dismiss.isPending && dismiss.variables === suggestion.id}
                onPress={() => void onDismiss(suggestion.id)}
              />
            )}
          </SuggestionCard>
        );
      })}
    </View>
  );
}

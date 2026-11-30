import { router } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Pressable, ScrollView, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { IconCircle } from '@/components/IconCircle';
import { RoleBadge } from '@/components/RoleBadge';
import { useSelectedHousehold } from '@/features/household/SelectedHouseholdProvider';
import { useHouseholds } from '@/features/household/useHouseholds';
import { useTheme } from '@/theme';

// HH-10 世帯の切り替え（OS のシート）。ヘッダーの世帯名から開く。世帯が1つだけのときも開ける（2つ目の世帯の入口）。
// 19.4：世帯とアクションを、アプリのほかのカードとそろえた角丸のカードで並べる（2026-11-30 にユーザーが決定）
export default function SwitchHouseholdScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const households = useHouseholds();
  const { state, select } = useSelectedHousehold();
  const selectedId = state.status === 'selected' ? state.household.id : null;

  return (
    // シートの見出しの下に一覧がもぐらないように、見出しの分だけ中身を下げる
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ padding: theme.space.lg, gap: theme.space.xl }}
    >
      <View style={{ gap: theme.space.sm }}>
        <AppText variant="subheadline" color="secondary">
          {t('household.switcher.joined')}
        </AppText>
        {households.data?.map((household) => {
          const selected = household.id === selectedId;
          return (
            <SheetCard
              key={household.id}
              selected={selected}
              accessibilityLabel={household.name}
              onPress={() => {
                select(household.id);
                router.back();
              }}
            >
              <IconCircle symbol={{ ios: 'house', android: 'home' }} />
              <AppText variant="headline" numberOfLines={1} style={{ flex: 1 }}>
                {household.name}
              </AppText>
              <View style={{ alignSelf: 'center' }}>
                <RoleBadge role={household.role} />
              </View>
              {/* 表示中の印。枠の色だけに頼らず、✓ でも示す */}
              {selected && (
                <SymbolView
                  name={{ ios: 'checkmark', android: 'check' }}
                  size={theme.size.icon.md}
                  tintColor={theme.color.accent.default}
                  style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
                  accessibilityElementsHidden
                  importantForAccessibility="no-hide-descendants"
                />
              )}
            </SheetCard>
          );
        })}
      </View>

      <View style={{ gap: theme.space.sm }}>
        <AppText variant="subheadline" color="secondary">
          {t('household.switcher.others')}
        </AppText>
        <ActionCard
          symbol={{ ios: 'plus', android: 'add' }}
          title={t('household.create')}
          description={t('household.switcher.createHint')}
          onPress={() => router.replace('/households/new')}
        />
        <ActionCard
          symbol={{ ios: 'person.badge.plus', android: 'person_add' }}
          title={t('household.join')}
          description={t('household.switcher.joinHint')}
          onPress={() => router.replace('/join')}
        />
      </View>
    </ScrollView>
  );
}

/** シートの中の角丸のカード。地は bg/surface（後ろが透けても読めるように）。selected なら accent の太い枠 */
function SheetCard({
  selected = false,
  accessibilityLabel,
  onPress,
  children,
}: {
  selected?: boolean;
  accessibilityLabel: string;
  onPress: () => void;
  children: ReactNode;
}) {
  const theme = useTheme();
  const edge = selected ? theme.borderWidth.thick : theme.borderWidth.hairline;
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={accessibilityLabel}
      accessibilityState={{ selected }}
      onPress={onPress}
      style={({ pressed }) => ({
        flexDirection: 'row',
        alignItems: 'center',
        gap: theme.space.md,
        // 枠の太さのぶん内側を狭め、中身の位置をほかのカードとそろえる
        padding: theme.space.lg - edge,
        borderRadius: theme.radius.lg,
        borderWidth: edge,
        borderColor: selected ? theme.color.accent.default : theme.color.border.subtle,
        backgroundColor: pressed ? theme.color.bg.subtle : theme.color.bg.surface,
      })}
    >
      {children}
    </Pressable>
  );
}

/** アクションのカード。左にアイコンの円、右に名前と1行の説明、右端に「›」 */
function ActionCard({
  symbol,
  title,
  description,
  onPress,
}: {
  symbol: { ios: string; android: string };
  title: string;
  description: string;
  onPress: () => void;
}) {
  const theme = useTheme();
  return (
    <SheetCard accessibilityLabel={title} onPress={onPress}>
      <IconCircle symbol={symbol} />
      <View style={{ flex: 1, gap: theme.space.xs }}>
        <AppText variant="headline">{title}</AppText>
        <AppText variant="subheadline" color="secondary">
          {description}
        </AppText>
      </View>
      <AppText color="tertiary">›</AppText>
    </SheetCard>
  );
}

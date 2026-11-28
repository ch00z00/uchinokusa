import { SymbolView } from 'expo-symbols';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Pressable, ScrollView, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { useTheme } from '@/theme';

// SET-05 ヘルプ・FAQ（19.4）。よくある質問を角丸のカードで並べ、押すと答えを開閉する。通信なしで読めるよう、文言はアプリに入れる
const questions = ['invite', 'roles', 'schedule', 'notInToday', 'mistake', 'archive', 'households'] as const;

export default function HelpScreen() {
  const theme = useTheme();
  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ paddingVertical: theme.space.lg, gap: theme.space.sm }}
    >
      {questions.map((key) => (
        <Question key={key} id={key} />
      ))}
    </ScrollView>
  );
}

function Question({ id }: { id: (typeof questions)[number] }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const [open, setOpen] = useState(false);
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityState={{ expanded: open }}
      onPress={() => setOpen((v) => !v)}
      style={({ pressed }) => ({
        marginHorizontal: theme.space.lg,
        padding: theme.space.lg,
        gap: theme.space.sm,
        borderRadius: theme.radius.lg,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
        backgroundColor: pressed ? theme.color.bg.subtle : theme.color.bg.surface,
      })}
    >
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: theme.space.sm }}>
        <AppText variant="headline" style={{ flex: 1 }}>
          {t(`help.questions.${id}.q`)}
        </AppText>
        <SymbolView
          name={{ ios: open ? 'chevron.up' : 'chevron.down', android: open ? 'expand_less' : 'expand_more' }}
          size={theme.size.icon.sm}
          tintColor={theme.color.text.tertiary}
          style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
          accessibilityElementsHidden
          importantForAccessibility="no-hide-descendants"
        />
      </View>
      {open && <AppText color="secondary">{t(`help.questions.${id}.a`)}</AppText>}
    </Pressable>
  );
}

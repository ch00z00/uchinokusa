import { SymbolView } from 'expo-symbols';
import { useTranslation } from 'react-i18next';
import { Linking, Pressable, ScrollView, View } from 'react-native';

import { AppText } from '@/components/AppText';
import { useTheme } from '@/theme';

// SET-06 データの提供元（weather-advice 6.1）。アプリが使う外部のデータの帰属を、リンクつきのカードで並べる。
// 天気（Open-Meteo）は天気のカードにもリンクを置く。地名（GeoNames）は、地域から天気の地点を引くのに使うだけで
// 画面には出さないが、帰属をここに載せる（design.md の「openmeteo」の項）
const credits = [
  { id: 'weather', text: 'Weather data by Open-Meteo.com', url: 'https://open-meteo.com/' },
  { id: 'location', text: 'Location data based on GeoNames', url: 'https://www.geonames.org/' },
] as const;

export default function CreditsScreen() {
  const theme = useTheme();
  const { t } = useTranslation();
  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ paddingVertical: theme.space.lg, gap: theme.space.sm }}
    >
      {credits.map((credit) => (
        <Pressable
          key={credit.id}
          accessibilityRole="link"
          accessibilityLabel={credit.text}
          accessibilityHint={t(`credits.${credit.id}.description`)}
          onPress={() => void Linking.openURL(credit.url)}
          style={({ pressed }) => ({
            marginHorizontal: theme.space.lg,
            padding: theme.space.lg,
            flexDirection: 'row',
            alignItems: 'center',
            gap: theme.space.md,
            borderRadius: theme.radius.lg,
            borderWidth: theme.borderWidth.hairline,
            borderColor: theme.color.border.subtle,
            backgroundColor: pressed ? theme.color.bg.subtle : theme.color.bg.surface,
          })}
        >
          <View style={{ flex: 1, gap: theme.space.xs }}>
            <AppText variant="headline">{credit.text}</AppText>
            <AppText variant="subheadline" color="secondary">
              {t(`credits.${credit.id}.description`)}
            </AppText>
          </View>
          <SymbolView
            name={{ ios: 'arrow.up.right.square', android: 'open_in_new' }}
            size={theme.size.icon.sm}
            tintColor={theme.color.text.tertiary}
            style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
          />
        </Pressable>
      ))}
    </ScrollView>
  );
}

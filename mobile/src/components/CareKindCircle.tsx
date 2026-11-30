import { View } from 'react-native';

import { normalizeCareKind, type CareKind } from '@/features/task/careTask';
import { useTheme } from '@/theme';

import { CareKindIcon } from './CareKindIcon';

/**
 * 作業の種類の色で塗った円に、白抜きの作業のアイコン（アプリの層。foundations.md の 5章の CareKindCircle。19.4）。
 * 今日のカード・植物の一覧のカード・植物の詳細のお手入れと履歴でそろえて使う。直径 icon/xl、アイコンは icon/md
 */
export function CareKindCircle({ kind }: { kind: CareKind | string }) {
  const theme = useTheme();
  const normalized = normalizeCareKind(kind);
  return (
    <View
      style={{
        width: theme.size.icon.xl,
        height: theme.size.icon.xl,
        borderRadius: theme.radius.full,
        backgroundColor: theme.color.care[normalized],
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      <CareKindIcon kind={normalized} size="md" color={theme.color.bg.surface} />
    </View>
  );
}

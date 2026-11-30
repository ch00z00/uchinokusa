import { View } from 'react-native';

import { normalizeCareKind, type CareKind } from '@/features/task/careTask';
import { useTheme } from '@/theme';

import { CareKindIcon } from './CareKindIcon';

type Props = {
  kind: CareKind | string;
  /** md：直径 icon/xl・アイコン icon/md（一覧のカードや行）。sm：直径 icon/lg・アイコン icon/sm（最後にしたお手入れの小さなカード） */
  size?: 'sm' | 'md';
};

/**
 * 作業の種類の色で塗った円に、白抜きの作業のアイコン（アプリの層。foundations.md の 5章の CareKindCircle。19.4）。
 * 今日のカード・植物の一覧のカード・植物の詳細のお手入れと履歴でそろえて使う。直径 icon/xl、アイコンは icon/md
 */
export function CareKindCircle({ kind, size = 'md' }: Props) {
  const theme = useTheme();
  const normalized = normalizeCareKind(kind);
  const diameter = size === 'sm' ? theme.size.icon.lg : theme.size.icon.xl;
  return (
    <View
      style={{
        width: diameter,
        height: diameter,
        borderRadius: theme.radius.full,
        backgroundColor: theme.color.care[normalized],
        alignItems: 'center',
        justifyContent: 'center',
      }}
    >
      <CareKindIcon kind={normalized} size={size} color={theme.color.bg.surface} />
    </View>
  );
}

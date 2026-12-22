import { router, useLocalSearchParams } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ActivityIndicator, Pressable, ScrollView, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Avatar } from '@/components/Avatar';
import { Badge } from '@/components/Badge';
import { useHeaderHitArea } from '@/components/HeaderTextButton';
import { IconCircle } from '@/components/IconCircle';
import { ListRow } from '@/components/ListRow';
import { RoleBadge } from '@/components/RoleBadge';
import { useMe } from '@/features/account/useMe';
import { leaveDecision } from '@/features/household/leave';
import { can } from '@/features/household/permissions';
import { useSelectedHousehold } from '@/features/household/SelectedHouseholdProvider';
import {
  useDeleteHousehold,
  useHouseholds,
  useMembers,
  useRemoveMember,
  type Household,
} from '@/features/household/useHouseholds';
import { useLocations } from '@/features/location/useLocations';
import { useArchivedPlants, usePlants } from '@/features/plant/usePlants';
import { confirm, notify } from '@/lib/confirm';
import { weatherStatusText } from '@/features/weather/weatherStatus';
import { formatDayWithYear, toDayString } from '@/lib/formatDate';
import { useTheme } from '@/theme';

// HH-01 世帯の管理（19.4）。設定（SET-01）の「世帯の管理」から開き、参加中のすべての世帯を開閉できるカードで並べる。
// 世帯の見出しのカードを押すと開き、中にメンバー・世帯の情報・削除か退出を出す。最初は表示中の世帯（householdId があればその世帯）を開く
export default function HouseholdsScreen() {
  const theme = useTheme();
  const { householdId } = useLocalSearchParams<{ householdId?: string }>();
  const { state } = useSelectedHousehold();
  const households = useHouseholds();
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(
    () => new Set([householdId ?? (state.status === 'selected' ? state.household.id : '')]),
  );
  const toggle = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      // 世帯と世帯の間は space/lg。1つの世帯の中のカードの間は space/md（半分でよいとユーザーが指摘）
      contentContainerStyle={{ paddingVertical: theme.space.lg, gap: theme.space.lg }}
    >
      {households.isPending && <ActivityIndicator color={theme.color.text.secondary} />}
      {households.data?.map((household) => (
        <HouseholdSection
          key={household.id}
          household={household}
          expanded={expanded.has(household.id)}
          onToggle={() => toggle(household.id)}
        />
      ))}
    </ScrollView>
  );
}

/** 角丸のカード（一覧のカードと同じ見た目）。中に行を並べるときは、行の区切りの線をカードの中に収める */
function Card({ children }: { children: ReactNode }) {
  const theme = useTheme();
  return (
    <View
      style={{
        marginHorizontal: theme.space.lg,
        borderRadius: theme.radius.lg,
        borderWidth: theme.borderWidth.hairline,
        borderColor: theme.color.border.subtle,
        backgroundColor: theme.color.bg.surface,
        overflow: 'hidden',
      }}
    >
      {children}
    </View>
  );
}

/** 世帯の情報の行の左のアイコン */
function InfoIcon({ ios, android }: { ios: string; android: string }) {
  const theme = useTheme();
  return (
    <SymbolView
      name={{ ios, android } as never}
      size={theme.size.icon.md}
      tintColor={theme.color.accent.default}
      style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    />
  );
}

/** カードの中の見出しの行（見出しと、右の操作） */
function CardHeader({ title, action }: { title: string; action?: ReactNode }) {
  const theme = useTheme();
  return (
    <View
      style={{
        flexDirection: 'row',
        alignItems: 'center',
        justifyContent: 'space-between',
        minHeight: theme.size.tapMin,
        paddingLeft: theme.space.lg,
        paddingRight: theme.space.sm,
        paddingTop: theme.space.sm,
      }}
    >
      <AppText variant="headline">{title}</AppText>
      {action}
    </View>
  );
}

/** 世帯の見出しのカード（押すと開閉）と、開いているときの中身 */
function HouseholdSection({
  household,
  expanded,
  onToggle,
}: {
  household: Household;
  expanded: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const theme = useTheme();
  const hitArea = useHeaderHitArea();
  const isOwner = can(household.role, 'manageHousehold');
  const [pressed, setPressed] = useState(false);
  return (
    // 1つの世帯（見出しと中身）を、bg/subtle の角丸の枠で囲んで、まとまりを見せる（2026-11-29 にユーザーが決定）。
    // 中のカードは左右に space/lg を空けているので、枠は画面の端から space/sm にし、カードを枠の中に収める
    <View
      style={{
        gap: theme.space.md,
        marginHorizontal: theme.space.sm,
        paddingVertical: theme.space.md,
        borderRadius: theme.radius.lg,
        backgroundColor: theme.color.bg.subtle,
      }}
    >
      <Card>
        {/* 開閉のボタンと鉛筆のボタンは、入れ子にせず横に並べる。入れ子にすると、iOS は中身をまとめて1つのボタンとして
            読み上げ、鉛筆を VoiceOver（と Maestro）で選べない（weather-advice 7.1）。押したときの色は行全体に付ける */}
        <View
          style={{
            flexDirection: 'row',
            alignItems: 'center',
            gap: theme.space.md,
            backgroundColor: pressed ? theme.color.bg.subtle : undefined,
          }}
        >
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ expanded }}
            onPress={onToggle}
            onPressIn={() => setPressed(true)}
            onPressOut={() => setPressed(false)}
            style={{
              flex: 1,
              flexDirection: 'row',
              alignItems: 'center',
              gap: theme.space.md,
              paddingVertical: theme.space.lg,
              paddingLeft: theme.space.lg,
            }}
          >
            <IconCircle symbol={{ ios: 'house', android: 'home' }} />
            {/* 世帯名と自分のロールを両端に（justify between） */}
            <AppText variant="title3" numberOfLines={2} style={{ flex: 1 }}>
              {household.name}
            </AppText>
            {/* Badge は上に寄せる作りなので、包んで上下の中央にそろえる */}
            <View style={{ alignSelf: 'center' }}>
              <RoleBadge role={household.role} />
            </View>
          </Pressable>
          {/* 世帯名と地域の変更はオーナーだけ（要件2-5、4-2）。開いているときに、鉛筆のボタンでモーダルを開く */}
          {expanded && isOwner && (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={t('household.edit.open')}
              style={hitArea}
              onPress={() => router.push({ pathname: '/households/edit', params: { householdId: household.id } })}
            >
              <SymbolView
                name={{ ios: 'pencil', android: 'edit' }}
                size={theme.size.icon.md}
                tintColor={theme.color.accent.default}
                style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
              />
            </Pressable>
          )}
          {/* 矢印も押すと開閉する。読み上げでは左の開閉のボタンと重なるので、読み上げの対象から外す */}
          <Pressable
            onPress={onToggle}
            onPressIn={() => setPressed(true)}
            onPressOut={() => setPressed(false)}
            accessibilityElementsHidden
            importantForAccessibility="no-hide-descendants"
            style={{ alignSelf: 'stretch', justifyContent: 'center', paddingRight: theme.space.lg }}
          >
            <SymbolView
              name={{
                ios: expanded ? 'chevron.up' : 'chevron.down',
                android: expanded ? 'expand_less' : 'expand_more',
              }}
              size={theme.size.icon.sm}
              tintColor={theme.color.text.tertiary}
              style={{ width: theme.size.icon.sm, height: theme.size.icon.sm }}
            />
          </Pressable>
        </View>
      </Card>
      {/* 開いている世帯だけ、メンバーなどを取りに行く */}
      {expanded && <HouseholdDetail household={household} />}
    </View>
  );
}

function HouseholdDetail({ household }: { household: Household }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const hitArea = useHeaderHitArea();
  const me = useMe();
  const members = useMembers(household.id);
  const plants = usePlants(household.id, '');
  const archived = useArchivedPlants(household.id);
  const locations = useLocations(household.id);
  const remove = useRemoveMember(household.id);
  const deleteHousehold = useDeleteHousehold(household.id);
  const isOwner = can(household.role, 'manageHousehold');
  const params = { householdId: household.id };

  const leave = async () => {
    if (!members.data || !me.data) return;
    const decision = leaveDecision(household.role, members.data.length);
    if (decision === 'transferRequired') {
      // 要件2-8：唯一のオーナーは、ほかにメンバーがいれば退出できない。先にオーナー権限を移す
      const go = await confirm({
        title: t('household.leave.transferRequiredTitle'),
        message: t('household.leave.transferRequiredMessage'),
        confirmLabel: t('household.transfer.title'),
        cancelLabel: t('common.cancel'),
      });
      if (go) router.push({ pathname: '/settings/household/transfer', params });
      return;
    }
    if (decision === 'deleteRequired') {
      notify(t('household.leave.deleteRequiredTitle'), t('household.leave.deleteRequiredMessage'));
      return;
    }
    const ok = await confirm({
      title: t('household.leave.confirmTitle', { name: household.name }),
      message: t('household.leave.confirmMessage'),
      confirmLabel: t('household.leave.action'),
      cancelLabel: t('common.cancel'),
      destructive: true,
    });
    if (ok) remove.mutate({ userId: me.data.id, self: true }, { onSuccess: () => router.dismissTo('/settings') });
  };

  const destroy = async () => {
    const ok = await confirm({
      title: t('household.delete.confirmTitle', { name: household.name }),
      message: t('household.delete.confirmMessage'),
      confirmLabel: t('household.delete.confirm'),
      cancelLabel: t('common.cancel'),
      destructive: true,
    });
    if (ok) deleteHousehold.mutate(undefined, { onSuccess: () => router.dismissTo('/settings') });
  };

  const actionError = remove.error ?? deleteHousehold.error;
  const region = [household.regionPrefecture, household.regionCity].filter(Boolean).join(' ');
  const plantCount = plants.data?.length;
  const archivedCount = archived.data?.length ?? 0;

  return (
    <>
      {/* 2. メンバー（HH-02 をここに入れた）。見出しと「メンバー追加」もカードの中に置く */}
      <View style={{ gap: theme.space.sm }}>
        <Card>
          <CardHeader
            title={t('household.members.title')}
            action={
              // 招待はオーナーだけ（要件3-1、4-2）。招待中の一覧（取り消しもできる）を開き、そこから新しい招待を作る
              isOwner ? (
                <Pressable
                  accessibilityRole="button"
                  style={[hitArea, { flexDirection: 'row', gap: theme.space.xs, paddingHorizontal: theme.space.sm }]}
                  onPress={() => router.push({ pathname: '/settings/household/invitations', params })}
                >
                  <SymbolView
                    name={{ ios: 'person.badge.plus', android: 'person_add' }}
                    size={theme.size.icon.md}
                    tintColor={theme.color.accent.default}
                    style={{ width: theme.size.icon.md, height: theme.size.icon.md }}
                    accessibilityElementsHidden
                    importantForAccessibility="no-hide-descendants"
                  />
                  <AppText variant="subheadline" color="accent">
                    {t('household.members.add')}
                  </AppText>
                </Pressable>
              ) : undefined
            }
          />
          {members.isPending && (
            <ActivityIndicator color={theme.color.text.secondary} style={{ padding: theme.space.lg }} />
          )}
          {members.isError && (
            <AppText color="secondary" style={{ padding: theme.space.lg }}>
              {t(errorMessageKey(members.error))}
            </AppText>
          )}
          {members.data?.map((member) => {
            const self = member.userId === me.data?.id;
            return (
              <ListRow
                key={member.userId}
                leading={<Avatar name={member.displayName} kind="person" />}
                title={self ? t('household.members.self', { name: member.displayName }) : member.displayName}
                accessory={<RoleBadge role={member.role} />}
                navigates={isOwner && !self}
                onPress={
                  isOwner && !self
                    ? () =>
                        router.push({
                          pathname: '/settings/household/members/[userId]',
                          params: { userId: member.userId, ...params },
                        })
                    : undefined
                }
              />
            );
          })}
        </Card>
        {/* 注釈はカードの中身の位置にそろえ、左右を広めに空ける */}
        <AppText variant="footnote" color="secondary" style={{ paddingHorizontal: theme.space.xl }}>
          {t('household.members.rolesHelp')}
        </AppText>
      </View>

      {/* 3. 世帯の情報。見出しもカードの中に置き、項目ごとにアイコンを付ける */}
      <Card>
        <CardHeader title={t('household.info.title')} />
        <ListRow
          leading={<InfoIcon ios="leaf" android="potted_plant" />}
          title={t('household.info.plants')}
          // 管理中とアーカイブを、右に縦に並べる
          trailing={
            // 管理中とアーカイブはタグ（Badge）で縦に並べる
            <View style={{ alignItems: 'flex-end', gap: theme.space.xs }}>
              {/* Badge は左に寄せる作りなので、包んで右端をそろえる */}
              <View>
                <Badge label={t('household.info.active', { count: plantCount ?? 0 })} tone="accent" />
              </View>
              <View>
                <Badge label={t('household.info.archived', { count: archivedCount })} />
              </View>
            </View>
          }
        />
        {/* 置き場所（LOC-01）。閲覧者も一覧は見られるので、全員に出す（2026-11-20） */}
        <ListRow
          leading={<InfoIcon ios="mappin.and.ellipse" android="location_on" />}
          title={t('location.list.title')}
          detail={locations.data ? t('household.info.locationCount', { count: locations.data.length }) : ''}
          navigates
          onPress={() => router.push({ pathname: '/settings/household/locations', params })}
        />
        {/* 地域の下に、天気にどう使われているか（weather-advice 6.1。2026-12-16 にユーザーが決定）。メンバー全員に出す */}
        <ListRow
          leading={<InfoIcon ios="map" android="map" />}
          title={t('household.info.region')}
          detail={region || t('plantDetail.unset')}
          note={weatherStatusText(household.weatherStatus, t)}
        />
        <ListRow
          leading={<InfoIcon ios="calendar" android="calendar_today" />}
          title={t('household.info.createdOn')}
          detail={formatDayWithYear(toDayString(new Date(household.createdAt)))}
        />
      </Card>

      {/* 4. 退出か削除。オーナーは削除、ほかのロールは退出（オーナーが抜けるときは、先にオーナー権限を移す） */}
      <View style={{ gap: theme.space.sm }}>
        {isOwner ? (
          <ListRow
            card
            title={t('household.delete.action')}
            destructive
            deleteIcon
            disabled={deleteHousehold.isPending}
            onPress={() => void destroy()}
          />
        ) : (
          <ListRow
            card
            title={t('household.leave.action')}
            destructive
            disabled={!members.data || !me.data || remove.isPending}
            onPress={() => void leave()}
          />
        )}
        {actionError && (
          <AppText variant="footnote" color="danger" style={{ paddingHorizontal: theme.space.lg }}>
            {t(errorMessageKey(actionError))}
          </AppText>
        )}
      </View>
    </>
  );
}

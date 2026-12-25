import { MenuView } from '@expo/ui/community/menu';
import type { TFunction } from 'i18next';
import { router, Stack } from 'expo-router';
import { SymbolView } from 'expo-symbols';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { ActivityIndicator, Alert, Platform, Pressable, RefreshControl, SectionList, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { CompleteButton } from '@/components/CompleteButton';
import { EmptyState } from '@/components/EmptyState';
import { HeaderTextButton } from '@/components/HeaderTextButton';
import { SegmentTabs } from '@/components/SegmentTabs';
import { SelectionCheck } from '@/components/SelectionCheck';
import { TaskCard } from '@/components/TaskCard';
import { WeatherCard } from '@/components/WeatherCard';
import { can } from '@/features/household/permissions';
import { householdSwitcherOptions } from '@/features/household/HouseholdSwitcher';
import { useSelectedHousehold } from '@/features/household/SelectedHouseholdProvider';
import { usePlants } from '@/features/plant/usePlants';
import { todaySuggestionText } from '@/features/suggestion/suggestionText';
import { normalizeCareKind, type CareKind } from '@/features/task/careTask';
import { taskTitle } from '@/features/task/taskText';
import {
  groupTodayItems,
  todayGroupings,
  todaySuggestion,
  type TodayGrouping,
  type TodayItem,
  type TodayList,
} from '@/features/today/todayList';
import { toggleSelection } from '@/features/today/batch';
import { useCompletionFlow } from '@/features/today/useCompletionFlow';
import { useToday, useTodayGrouping } from '@/features/today/useToday';
import { formatDay, formatMonthDay, formatWeekday } from '@/lib/formatDate';
import { WeatherAdviceList } from '@/features/weather/WeatherAdviceList';
import { showsWeatherHint } from '@/features/weather/weatherAdvice';
import { WeatherHint } from '@/features/weather/WeatherHint';
import { useTheme } from '@/theme';
import { size, space } from '@/theme/tokens';

// TODAY-01 ホーム（今日やること。要件9。2026-12-18 に画面の名前を「今日」から「ホーム」に改めた）。予定日が今日以前の未完了のタスクを、TaskCard で並べる。
// 表示の切り替え（予定日順・置き場所ごと・作業の種類ごと）は、ヘッダーの右の OS のメニュー（2026-11-23 に決定）
export default function TodayScreen() {
  const { t } = useTranslation();
  const theme = useTheme();
  const { state } = useSelectedHousehold();
  const householdId = state.status === 'selected' ? state.household.id : '';
  const canEdit = state.status === 'selected' && can(state.household.role, 'edit');
  // 地域が足りず天気を使えないときの案内（オーナーだけ。weather-advice 要件1-8）
  const weatherHint =
    state.status === 'selected' && showsWeatherHint(state.household.weatherStatus, state.household.role)
      ? (state.household.weatherStatus as 'region_incomplete' | 'place_not_found')
      : undefined;
  const today = useToday(householdId);
  const [grouping, setGrouping] = useTodayGrouping();
  // 引っぱって取り直しているあいだだけ、スピナーを出す。シートを開いたときや完了のあとの裏の取り直し
  // （isRefetching）で出すと、一覧が下にずれてスピナーが出たままに見えるため（2026-11-23）
  const [pulling, setPulling] = useState(false);
  // まとめて完了の選択モード（TODAY-06）。null なら選択モードでない
  const [selection, setSelection] = useState<Set<string> | null>(null);
  const items = today.data?.items ?? [];
  // 今日のタスクがなくなったら、選択モードを終える
  if (selection !== null && today.data && items.length === 0) setSelection(null);
  // 一覧にないタスク（ほかの人が記録した、など）は、選んだものから外して数える
  const selectedIds = selection === null ? [] : items.filter((i) => selection.has(i.task.id)).map((i) => i.task.id);
  const pullToRefresh = async () => {
    setPulling(true);
    try {
      await today.refetch();
    } finally {
      setPulling(false);
    }
  };

  return (
    <>
      <Stack.Screen
        options={
          selection !== null
            ? selectionHeaderOptions({
                allSelected: selectedIds.length === items.length,
                onToggleAll: () =>
                  setSelection(selectedIds.length === items.length ? new Set() : new Set(items.map((i) => i.task.id))),
                onCancel: () => setSelection(null),
                t,
              })
            : {
                ...householdSwitcherOptions,
                ...groupingMenuOptions(grouping, setGrouping, t, {
                  // 長押しでできることの説明（TODAY-07）。長押しのメニューは編集者以上だけなので、説明も編集者以上
                  onInfo: canEdit ? () => router.push('/today/help') : undefined,
                  tintColor: theme.color.accent.default,
                }),
              }
        }
      />
      {today.isError && !today.data ? (
        <View style={{ padding: theme.space.lg, gap: theme.space.md }}>
          <AppText color="secondary">{t(errorMessageKey(today.error))}</AppText>
          <Button title={t('common.retry')} variant="secondary" onPress={() => void today.refetch()} />
        </View>
      ) : !today.data ? (
        <View style={{ padding: theme.space.xl }}>
          <ActivityIndicator color={theme.color.text.secondary} />
        </View>
      ) : (
        <TodaySections
          householdId={householdId}
          list={today.data}
          grouping={grouping}
          canEdit={canEdit}
          weatherHint={weatherHint}
          refreshing={pulling}
          onRefresh={() => void pullToRefresh()}
          selection={selection}
          selectedIds={selectedIds}
          onSelectionChange={setSelection}
        />
      )}
    </>
  );
}

function TodaySections({
  householdId,
  list,
  grouping,
  canEdit,
  weatherHint,
  refreshing,
  onRefresh,
  selection,
  selectedIds,
  onSelectionChange,
}: {
  householdId: string;
  list: TodayList;
  grouping: TodayGrouping;
  canEdit: boolean;
  /** 地域が足りないときの案内の状態。出さないなら undefined */
  weatherHint?: 'region_incomplete' | 'place_not_found';
  refreshing: boolean;
  onRefresh: () => void;
  /** 選択モードで選んだタスク。null なら選択モードでない */
  selection: Set<string> | null;
  /** 選んだタスクのうち、一覧にあるもの */
  selectedIds: string[];
  onSelectionChange: (next: Set<string> | null) => void;
}) {
  const { t } = useTranslation();
  const theme = useTheme();
  const insets = useSafeAreaInsets();
  const { complete, completeMany, batchPending } = useCompletionFlow(householdId);
  const selecting = selection !== null;
  // 「タスク」「提案」の切り替え（2026-12-20 にユーザーが指示。タスクと提案が混ざって見づらいため）
  const [tab, setTab] = useState<'tasks' | 'suggestions'>('tasks');
  const changeTab = (next: 'tasks' | 'suggestions') => {
    // 提案に切り替えたら、まとめて完了の選択モードを終える
    if (next !== 'tasks' && selecting) onSelectionChange(null);
    setTab(next);
  };
  // 下の「N件を完了」の位置（Toast・Snackbar と同じく、タブバーの上）
  const barBottom = insets.bottom + theme.space['2xl'] * 2;

  const submitBatch = async () => {
    const chosen = list.items.filter((i) => selectedIds.includes(i.task.id));
    const failed = await completeMany(chosen);
    // 全部うまくいけば選択モードを終え、失敗した分は選んだまま残す
    onSelectionChange(failed.length === 0 ? null : new Set(failed));
  };
  const sections = groupTodayItems(list.items, grouping, t('plants.list.locationUnset')).map((section) => ({
    ...section,
    // 作業の種類ごとの見出しは、種類の名前
    title: grouping === 'kind' ? t(`care.kind.${section.key as CareKind}`) : section.title,
    data: section.items,
  }));

  return (
    <>
      <SectionList
        contentInsetAdjustmentBehavior="automatic"
        sections={tab !== 'tasks' || list.items.length === 0 ? [] : sections}
        keyExtractor={(item) => item.task.id}
        // 選択モードでは、下の「N件を完了」に最後の項目が隠れないように、下に余白を足す
        contentContainerStyle={{
          padding: theme.space.lg,
          // ヘッダーのすぐ下に日付を出すので、上の余白は小さくする（広すぎるとユーザーが指摘）
          paddingTop: theme.space.sm,
          gap: theme.space.md,
          paddingBottom: selecting ? barBottom + theme.size.tapMin + theme.space.lg : theme.space.lg,
        }}
        stickySectionHeadersEnabled={false}
        refreshControl={<RefreshControl refreshing={refreshing} onRefresh={onRefresh} />}
        renderSectionHeader={({ section }) =>
          section.title ? (
            <AppText variant="headline" style={{ paddingTop: theme.space.md, paddingHorizontal: theme.space.md }}>
              {section.title}
            </AppText>
          ) : null
        }
        ListHeaderComponent={
          // 先頭に、その日の日付を画面の見出しの大きさで、その下に曜日を本文の大きさで
          // （19.4。2026-12-18 に「今日」の見出しをやめて日付を大きくし、12-20 に曜日を下の行に分けた）。
          // 長押しの説明は、ヘッダーの「ⓘ」から開く。
          // 日付の下に、今日の天気（weather-advice 要件3。天気がなければ出さない。2026-12-16 にユーザーが決定）。
          // その下に「タスク」「提案」の切り替え。天気と地域の案内は、どちらのタブでも出す
          <View style={{ gap: theme.space.md }}>
            <View accessible accessibilityRole="header" accessibilityLabel={formatDay(list.date)}>
              <AppText variant="largeTitle">{formatMonthDay(list.date)}</AppText>
              <AppText color="secondary">{formatWeekday(list.date)}</AppText>
            </View>
            {list.weather && <WeatherCard weather={list.weather} />}
            {weatherHint && <WeatherHint householdId={householdId} status={weatherHint} />}
            {/* 切り替えの上は、ほかより広く空ける（gap の space/md に space/md を足して space/xl。2026-12-23 にユーザーが指示） */}
            <View style={{ marginTop: theme.space.md }}>
              <SegmentTabs
                accessibilityLabel={t('today.tabs.label')}
                tabs={[
                  { key: 'tasks', label: t('today.tabs.tasks'), count: list.items.length },
                  { key: 'suggestions', label: t('today.tabs.suggestions'), count: list.plantAdvice.length },
                ]}
                selected={tab}
                onChange={changeTab}
              />
            </View>
          </View>
        }
        // 切り替えの下の中身（カード・区分の見出し・提案）は、左右を space/md 内側に寄せ、
        // 選んだセグメントの中身としてまとまって見せる（2026-12-23 にユーザーが指示）
        renderItem={({ item }) => (
          <View style={{ paddingHorizontal: theme.space.md }}>
            {selecting ? (
              <TodayTaskCard
                item={item}
                selected={selection.has(item.task.id)}
                onToggle={() => onSelectionChange(toggleSelection(selection, item.task.id))}
              />
            ) : (
              <TodayTaskCard
                item={item}
                onComplete={canEdit ? () => void complete(item) : undefined}
                // 長押しのメニューの「まとめて選択」：押したカードを選んだ状態で、選択モードに入る
                onStartSelection={canEdit ? () => onSelectionChange(new Set([item.task.id])) : undefined}
              />
            )}
          </View>
        )}
        ListEmptyComponent={
          tab === 'tasks' ? (
            <TodayEmpty householdId={householdId} next={list.next} canEdit={canEdit} />
          ) : list.plantAdvice.length > 0 ? (
            // タスクに結びつかない天気の提案（weather-advice 要件7-4）。タスクへの提案は、タスクのカードに出す。
            // 上の余白は、タスクのタブの区分の見出し（paddingTop: space.md）にそろえる（2026-12-20 にユーザーが指摘）
            <View style={{ paddingTop: theme.space.md, paddingHorizontal: theme.space.md }}>
              <WeatherAdviceList householdId={householdId} advice={list.plantAdvice} canEdit={canEdit} />
            </View>
          ) : (
            <EmptyState title={t('today.noSuggestions.title')} message={t('today.noSuggestions.message')} />
          )
        }
      />
      {selecting && (
        <View
          pointerEvents="box-none"
          style={{ position: 'absolute', left: 0, right: 0, bottom: barBottom, paddingHorizontal: theme.space.lg }}
        >
          <Button
            title={t('today.select.submit', { count: selectedIds.length })}
            disabled={selectedIds.length === 0}
            loading={batchPending}
            onPress={() => void submitBatch()}
          />
        </View>
      )}
    </>
  );
}

/**
 * 今日やることの1件。押すと植物の詳細（PLANT-10）。編集者以上には、右に完了のボタンと、長押しのメニュー
 * （スキップ・実施日を変えて記録・まとめて選択・植物の詳細。iOS は MenuView の長押しのメニュー、Android は OS のアラートの選択肢）。
 * 同じ操作を、読み上げのアクションからも選べる
 */
function TodayTaskCard({
  item,
  onComplete,
  onStartSelection,
  selected,
  onToggle,
}: {
  item: TodayItem;
  onComplete?: () => void;
  /** 選択モードで選んでいるか。渡すと、押すと選ぶ・外す（onToggle）カードになる */
  selected?: boolean;
  onToggle?: () => void;
  /** 長押しのメニューの「まとめて選択」。閲覧者には渡さない（長押しのメニューを出さない） */
  onStartSelection?: () => void;
}) {
  const { t } = useTranslation();
  const suggestion = todaySuggestion(item);
  const due = item.overdueDays === 0 || !item.task.nextDueOn ? t('today.dueToday') : formatDay(item.task.nextDueOn);
  const meta = [taskTitle(item.task, t), item.plant.locationName, due]
    .filter((part): part is string => Boolean(part))
    .join(t('today.separator'));
  const plantHref = { pathname: '/plants/[id]' as const, params: { id: item.plant.id } };
  const openSheet = (sheet: 'skip' | 'record') => {
    router.push({ pathname: `/today/[taskId]/${sheet}`, params: { taskId: item.task.id } });
  };
  // Android：長押しで OS のアラートの選択肢を出す
  const showAndroidMenu = () =>
    Alert.alert(taskTitle(item.task, t), item.plant.name, [
      { text: t('today.menu.skip'), onPress: () => openSheet('skip') },
      { text: t('today.menu.record'), onPress: () => openSheet('record') },
      { text: t('today.menu.select'), onPress: () => onStartSelection?.() },
      { text: t('common.cancel'), style: 'cancel' },
    ]);

  if (onToggle) {
    return (
      <TaskCard
        kind={normalizeCareKind(item.task.kind)}
        title={item.plant.name}
        meta={meta}
        overdueDays={item.overdueDays}
        conditionText={item.task.conditionText}
        selected={selected}
        onPress={onToggle}
        trailing={<SelectionCheck selected={selected === true} />}
      />
    );
  }
  // 長押しのメニューと、読み上げのアクションで選べる操作（編集者以上）
  const menu = onStartSelection
    ? ([
        { id: 'skip', title: t('today.menu.skip'), image: 'forward.end', run: () => openSheet('skip') },
        { id: 'record', title: t('today.menu.record'), image: 'calendar', run: () => openSheet('record') },
        { id: 'select', title: t('today.menu.select'), image: 'checkmark.circle', run: onStartSelection },
        { id: 'open', title: t('today.menu.open'), image: 'leaf', run: () => router.push(plantHref) },
      ] as const)
    : undefined;
  const card = (
    <TaskCard
      kind={normalizeCareKind(item.task.kind)}
      title={item.plant.name}
      meta={meta}
      overdueDays={item.overdueDays}
      conditionText={item.task.conditionText}
      suggestion={
        suggestion && (suggestion.kind === 'avoid' || suggestion.kind === 'conditional')
          ? { kind: suggestion.kind, text: todaySuggestionText(suggestion, t) }
          : undefined
      }
      accessibilityHint={t('today.openPlantHint')}
      onPress={() => router.push(plantHref)}
      onLongPress={menu && Platform.OS !== 'ios' ? showAndroidMenu : undefined}
      // 「植物の詳細」は、カードを押すのと同じなので読み上げのアクションには入れない
      accessibilityActions={menu?.filter((m) => m.id !== 'open').map((m) => ({ name: m.id, label: m.title }))}
      onAccessibilityAction={(event) => menu?.find((m) => m.id === event.nativeEvent.actionName)?.run()}
      action={
        onComplete && (
          <CompleteButton
            accessibilityLabel={t('today.complete.label', { task: taskTitle(item.task, t) })}
            onPress={onComplete}
          />
        )
      }
    />
  );
  if (!menu || Platform.OS !== 'ios') return card;
  // iOS：長押しで OS のメニュー。expo-router の Link.Menu は、包んだカードを読み上げ・UI テストから
  // 見えなくするため使わない（20.2 の E2E で見つけた）
  return (
    <MenuView
      shouldOpenOnLongPress
      actions={menu.map(({ id, title, image }) => ({ id, title, image }))}
      onPressAction={({ nativeEvent }) => menu.find((m) => m.id === nativeEvent.event)?.run()}
    >
      {card}
    </MenuView>
  );
}

/** 今日やることがないとき（要件9-6）。植物がなければ、植物の登録へ誘う */
function TodayEmpty({
  householdId,
  next,
  canEdit,
}: {
  householdId: string;
  next: TodayItem | undefined;
  canEdit: boolean;
}) {
  const { t } = useTranslation();
  // 植物の一覧（植物のタブと同じ取得。キャッシュがあれば通信しない）で、植物が1つもないかを見る
  const plants = usePlants(householdId, '');
  if (!next && plants.data?.length === 0) {
    return (
      <EmptyState
        title={t('today.noPlants.title')}
        message={t(canEdit ? 'today.noPlants.message' : 'today.noPlants.viewerMessage')}
      >
        {canEdit && <Button title={t('today.noPlants.action')} onPress={() => router.push('/plants/new')} />}
      </EmptyState>
    );
  }
  return (
    <EmptyState
      title={t('today.empty.title')}
      message={
        next?.task.nextDueOn
          ? t('today.empty.next', {
              plant: next.plant.name,
              task: taskTitle(next.task, t),
              date: formatDay(next.task.nextDueOn),
            })
          : t('today.empty.noSchedule')
      }
    />
  );
}

/**
 * ヘッダーの右の、表示の切り替えのメニュー（OS の層）。iOS はヘッダーのネイティブのメニューで、選んだ表示にチェックを付ける。
 * Android は @expo/ui の MenuView
 */
function groupingMenuOptions(
  grouping: TodayGrouping,
  setGrouping: (next: TodayGrouping) => void,
  t: TFunction,
  { onInfo, tintColor }: { onInfo?: () => void; tintColor: string },
) {
  const label = t('today.grouping.label');
  const infoLabel = t('today.help.open');
  return {
    // iOS では、右端に「ⓘ」（長押しでできることの説明）、その左に ↑↓ のメニューが並ぶ
    unstable_headerRightItems: () => [
      {
        type: 'menu' as const,
        label,
        icon: { type: 'sfSymbol' as const, name: 'arrow.up.arrow.down' as const },
        menu: {
          title: label,
          items: todayGroupings.map((g) => ({
            type: 'action' as const,
            label: t(`today.grouping.${g}`),
            state: g === grouping ? ('on' as const) : ('off' as const),
            onPress: () => setGrouping(g),
          })),
        },
      },
      ...(onInfo
        ? [
            {
              type: 'button' as const,
              label: infoLabel,
              accessibilityLabel: infoLabel,
              icon: { type: 'sfSymbol' as const, name: 'info.circle' as const },
              tintColor,
              onPress: onInfo,
            },
          ]
        : []),
    ],
    headerRight: () => (
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: space.lg }}>
        {onInfo && (
          <Pressable accessibilityRole="button" accessibilityLabel={infoLabel} onPress={onInfo}>
            <SymbolView
              name={{ ios: 'info.circle', android: 'info' }}
              size={size.icon.md}
              tintColor={tintColor}
              style={{ width: size.icon.md, height: size.icon.md }}
            />
          </Pressable>
        )}
        <MenuView
          title={label}
          actions={todayGroupings.map((g) => ({
            id: g,
            title: t(`today.grouping.${g}`),
            state: g === grouping ? ('on' as const) : ('off' as const),
          }))}
          onPressAction={({ nativeEvent }) => setGrouping(nativeEvent.event as TodayGrouping)}
        >
          <Pressable accessibilityRole="button" accessibilityLabel={label}>
            <AppText color="accent">{label}</AppText>
          </Pressable>
        </MenuView>
      </View>
    ),
  };
}

/**
 * 選択モードのヘッダー（TODAY-06）。左に「キャンセル」、右に「すべて選択」（全部選んでいれば「選択を解除」）。
 * ほかのダイアログの ✕（左上）・✓（右上）とそろえる（2026-12-25 にユーザーが指示。それまでは左右が逆）
 */
function selectionHeaderOptions({
  allSelected,
  onToggleAll,
  onCancel,
  t,
}: {
  allSelected: boolean;
  onToggleAll: () => void;
  onCancel: () => void;
  t: TFunction;
}) {
  const left = <HeaderTextButton title={t('today.select.cancel')} onPress={onCancel} />;
  const right = (
    <HeaderTextButton title={t(allSelected ? 'today.select.none' : 'today.select.all')} onPress={onToggleAll} />
  );
  return {
    headerLeft: () => left,
    unstable_headerLeftItems: () => [{ type: 'custom' as const, element: left, hidesSharedBackground: true }],
    headerRight: () => right,
    unstable_headerRightItems: () => [{ type: 'custom' as const, element: right, hidesSharedBackground: true }],
  };
}

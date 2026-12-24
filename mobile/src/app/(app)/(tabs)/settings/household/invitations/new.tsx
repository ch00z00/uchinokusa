import { SegmentedControl } from '@expo/ui/community/segmented-control';
import { router } from 'expo-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ScrollView, Share, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { AppText } from '@/components/AppText';
import { Button } from '@/components/Button';
import { ListRow } from '@/components/ListRow';
import { QRCodeView } from '@/components/QRCodeView';
import { InfoNote } from '@/components/InfoNote';
import { useManagedHousehold } from '@/features/household/useManagedHousehold';
import { useCreateInvitation, type CreatedInvitation, type InvitableRole } from '@/features/invitation/useInvitations';
import { formatDate } from '@/lib/formatDate';
import { useTheme } from '@/theme';

// INV-01 招待の作成 → INV-02 招待の共有（要件3-1、3-2）。
// 招待リンクの URL は作成のときにしか受け取れないので、作ったら同じモーダルのまま共有の表示に切り替える
export default function NewInvitationScreen() {
  const household = useManagedHousehold();
  if (!household) return null;
  return <NewInvitation householdId={household.id} householdName={household.name} />;
}

function NewInvitation({ householdId, householdName }: { householdId: string; householdName: string }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const create = useCreateInvitation(householdId);
  const [role, setRole] = useState<InvitableRole>('editor');

  return (
    <ScrollView
      contentInsetAdjustmentBehavior="automatic"
      contentContainerStyle={{ paddingVertical: theme.space.lg, gap: theme.space.xl }}
    >
      {create.data ? (
        <ShareInvitation invitation={create.data} householdName={householdName} />
      ) : (
        <>
          <AppText variant="callout" color="secondary" style={{ paddingHorizontal: theme.space.lg }}>
            {t('invitations.create.lead')}
          </AppText>
          <View>
            {(['editor', 'viewer'] as const).map((r) => (
              <ListRow
                key={r}
                title={t(`roles.${r}`)}
                subtitle={t(`roles.description.${r}`)}
                selected={role === r}
                onPress={() => setRole(r)}
              />
            ))}
          </View>
          <View style={{ paddingHorizontal: theme.space.lg, gap: theme.space.md }}>
            <InfoNote>{t('invitations.create.expiresNote')}</InfoNote>
            <Button
              title={t('invitations.create.submit')}
              loading={create.isPending}
              onPress={() => create.mutate(role)}
            />
            {create.isError && (
              <AppText variant="footnote" color="danger">
                {t(errorMessageKey(create.error))}
              </AppText>
            )}
          </View>
        </>
      )}
    </ScrollView>
  );
}

function ShareInvitation({ invitation, householdName }: { invitation: CreatedInvitation; householdName: string }) {
  const { t } = useTranslation();
  const theme = useTheme();
  const roleLabel = t(`roles.${invitation.role === 'editor' ? 'editor' : 'viewer'}`);

  // OS の共有シート（LINE、メッセージなど）
  const share = () =>
    void Share.share({
      message: t('invitations.share.message', { household: householdName, url: invitation.url, code: invitation.code }),
    });

  // 渡し方は OS の segmented control で切り替え、選んだものだけを出す（2026-12-24 にユーザーが指示）
  const methods = ['link', 'qr', 'code'] as const;
  const [method, setMethod] = useState<(typeof methods)[number]>('link');
  const notes = { link: 'linkNote', qr: 'qrNote', code: 'codeNote' } as const;

  return (
    <>
      <View style={{ paddingHorizontal: theme.space.lg, gap: theme.space.xs }}>
        <AppText variant="callout">{t('invitations.share.lead', { role: roleLabel })}</AppText>
        <InfoNote>{t('invitations.share.expires', { date: formatDate(invitation.expiresAt) })}</InfoNote>
      </View>
      <View style={{ paddingHorizontal: theme.space.lg, gap: theme.space.md }}>
        <SegmentedControl
          accessibilityLabel={t('invitations.share.tabs.label')}
          values={methods.map((m) => t(`invitations.share.tabs.${m}`))}
          selectedIndex={methods.indexOf(method)}
          onChange={(e) => setMethod(methods[e.nativeEvent.selectedSegmentIndex] ?? 'link')}
        />
        {/* 説明は、お手入れの「間隔」のセグメントとそろえ、アイコンなしの footnote にする */}
        <View style={{ paddingHorizontal: theme.space.md, gap: theme.space.md }}>
          <AppText variant="footnote" color="secondary">
            {t(`invitations.share.${notes[method]}`)}
          </AppText>
          {method === 'link' ? (
            <Button title={t('invitations.share.link')} onPress={share} />
          ) : method === 'qr' ? (
            <QRCodeView value={invitation.url} accessibilityLabel={t('invitations.share.qr')} />
          ) : (
            <AppText variant="largeTitle" selectable style={{ letterSpacing: theme.space.xs, textAlign: 'center' }}>
              {invitation.code}
            </AppText>
          )}
        </View>
      </View>
      <View style={{ paddingHorizontal: theme.space.lg }}>
        <Button title={t('invitations.share.done')} variant="secondary" onPress={() => router.back()} />
      </View>
    </>
  );
}

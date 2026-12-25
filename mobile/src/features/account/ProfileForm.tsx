import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Keyboard, View } from 'react-native';

import { errorMessageKey } from '@/api/errorMessage';
import { ApiError } from '@/api/errors';
import { AppText } from '@/components/AppText';
import { FormField } from '@/components/FormField';
import { FormHeader } from '@/components/FormHeader';
import { InfoNote } from '@/components/InfoNote';
import { useTheme } from '@/theme';

import { validateDisplayName, type DisplayNameError } from './displayName';

type Props = {
  initialName: string;
  onSubmit: (displayName: string) => void;
  pending: boolean;
  /** 送信の失敗（422 の入力のエラーは、入力欄の下に出す） */
  error: unknown;
};

/**
 * プロフィールの編集（SET-02）のフォーム。いまは表示名だけ（アバター画像は、API ができてから足す。HANDOFF-mobile.md の依頼10）。
 * 保存はヘッダーの右の ✓、閉じるのは左の ✕（FormHeader）
 */
export function ProfileForm({ initialName, onSubmit, pending, error }: Props) {
  const { t } = useTranslation();
  const theme = useTheme();
  const [name, setName] = useState(initialName);
  const [inputError, setInputError] = useState<DisplayNameError | null>(null);

  const submit = () => {
    const result = validateDisplayName(name);
    if (!result.ok) {
      setInputError(result.error);
      return;
    }
    setInputError(null);
    Keyboard.dismiss();
    onSubmit(result.value);
  };

  const serverField =
    error instanceof ApiError && error.code === 'validation_failed' ? error.fields.displayName : undefined;
  const fieldError = inputError ?? (serverField === 'required' || serverField === 'too_long' ? serverField : undefined);

  return (
    <View style={{ gap: theme.space.lg }}>
      <View style={{ gap: theme.space.xs }}>
        <FormField
          label={t('displayName.label')}
          value={name}
          onChangeText={(value) => {
            setName(value);
            setInputError(null);
          }}
          error={
            fieldError ? t(`displayName.errors.${fieldError}`) : serverField ? t('errors.validation_failed') : null
          }
          returnKeyType="done"
          onSubmitEditing={submit}
        />
        <InfoNote>{t('profile.edit.nameHint')}</InfoNote>
      </View>
      {error !== null && error !== undefined && serverField === undefined && (
        <AppText variant="footnote" color="danger">
          {t(errorMessageKey(error))}
        </AppText>
      )}
      <FormHeader saveLabel={t('common.save')} onSave={submit} saveDisabled={pending} dirty={name !== initialName} />
    </View>
  );
}

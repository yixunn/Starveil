import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, UploadSimple } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys, useSession } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import type { UserInfo } from '@/shared/api/types';
import { buttonClass } from '@/shared/ui/Button';
import { FormField } from '@/shared/ui/FormField';
import { PageHeader } from '@/shared/ui/PageHeader';
import { UserAvatar } from '@/shared/ui/UserAvatar';
import { updateNickname, uploadAvatar } from './api';
import { NICKNAME_MAX, avatarPreviewUrl, normalizeNickname, validateAvatarFile, validateNickname } from './profileModel';

function ProfileEditor({ user }: { user: UserInfo }) {
  const queryClient = useQueryClient();
  const original = user.user_nick_name || user.user_name || '';
  const [nickname, setNickname] = useState(original);
  const [avatarUrl, setAvatarUrl] = useState(avatarPreviewUrl(user));
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const trimmed = normalizeNickname(nickname);
  const nicknameError = validateNickname(nickname);
  const changed = trimmed !== original;

  const save = useMutation({
    mutationFn: () => updateNickname(trimmed),
    onSuccess: () => {
      setError('');
      setNotice('昵称已更新');
      void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
    },
    onError: (err) => {
      setNotice('');
      setError(err instanceof ApiError ? err.message : '保存失败，请稍后重试');
    },
  });

  const upload = useMutation({
    mutationFn: (file: File) => uploadAvatar(file),
    onSuccess: (data) => {
      setAvatarUrl(data.file);
      setError('');
      setNotice('头像已更新');
      void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
    },
    onError: (err) => {
      setNotice('');
      setError(err instanceof ApiError ? err.message : '头像上传失败，请稍后重试');
    },
  });

  const pickAvatar = (file: File | undefined) => {
    if (!file) return;
    const invalid = validateAvatarFile(file);
    if (invalid) {
      setNotice('');
      setError(invalid);
      return;
    }
    setError('');
    upload.mutate(file);
  };

  const submitNickname = () => {
    if (nicknameError || !changed || save.isPending) return;
    setError('');
    setNotice('');
    save.mutate();
  };

  return (
    <main className="screen-pad">
      <div className="page-shell-narrow">
        <Link
          to="/me"
          className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
        >
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <PageHeader title="编辑资料" lead="昵称保存后立即生效，头像上传成功即替换。" />

        <section className="surface-panel mt-10 p-6 md:p-8">
          <div className="flex flex-wrap items-center gap-6">
            <UserAvatar src={avatarUrl} className="size-24" />
            <div className="flex min-w-0 flex-col items-start gap-2">
              <label
                className={buttonClass(
                  'secondary',
                  'md',
                  upload.isPending ? 'pointer-events-none opacity-50' : 'cursor-pointer',
                )}
              >
                <UploadSimple className="size-4" aria-hidden />
                {upload.isPending ? '上传中…' : '更换头像'}
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  className="sr-only"
                  onChange={(event) => {
                    pickAvatar(event.target.files?.[0]);
                    event.target.value = '';
                  }}
                />
              </label>
              <p className="text-micro text-tertiary">支持 JPG / PNG / WebP，2MB 以内。</p>
            </div>
          </div>

          <form
            className="mt-8"
            onSubmit={(event) => {
              event.preventDefault();
              submitNickname();
            }}
          >
            <FormField
              label="昵称"
              value={nickname}
              maxLength={NICKNAME_MAX + 8}
              onChange={(event) => setNickname(event.target.value)}
              aria-label="昵称"
              placeholder="最多 32 个字"
              hint={`${Array.from(trimmed).length}/${NICKNAME_MAX}`}
            />
            <button
              type="submit"
              disabled={Boolean(nicknameError) || !changed || save.isPending}
              className={buttonClass('primary', 'lg', 'mt-6 w-full')}
            >
              {save.isPending ? '保存中…' : '保存昵称'}
            </button>
          </form>

          {error ? (
            <p role="alert" className="mt-4 rounded-control bg-danger/10 px-3.5 py-2.5 text-kicker text-danger">
              {error}
            </p>
          ) : null}
          {notice ? (
            <p className="mt-4 rounded-control bg-accent-soft px-3.5 py-2.5 text-kicker text-accent">{notice}</p>
          ) : null}
        </section>
      </div>
    </main>
  );
}

export function ProfilePage() {
  const session = useSession();
  return (
    <AuthGate title="登录后编辑资料" hint="昵称与头像跟账号绑定，请先登录。">
      {session.data ? <ProfileEditor user={session.data} /> : null}
    </AuthGate>
  );
}

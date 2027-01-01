/** 昵称上限与后端 UpdateNickname 一致：按 Unicode 字符数计，最多 32 个。 */
export const NICKNAME_MAX = 32;

/** 头像上传上限与后端 uploadAvatar 一致：2MB。 */
export const AVATAR_MAX_BYTES = 2 * 1024 * 1024;

export function normalizeNickname(raw: string): string {
  return raw.trim();
}

/** 校验昵称；通过返回 null，否则返回可直接展示的中文文案。 */
export function validateNickname(raw: string): string | null {
  const name = normalizeNickname(raw);
  if (!name) return '昵称不能为空';
  if (Array.from(name).length > NICKNAME_MAX) return `昵称最多 ${NICKNAME_MAX} 个字`;
  return null;
}

/** 校验头像文件；通过返回 null，否则返回错误文案。 */
export function validateAvatarFile(file: { type: string; size: number }): string | null {
  if (!file.type.startsWith('image/')) return '头像必须是图片文件';
  if (file.size > AVATAR_MAX_BYTES) return '头像图片不能超过 2MB';
  return null;
}

/** 头像地址优先用缩略图，其次原图；空串交给 UserAvatar 回落默认头像。 */
export function avatarPreviewUrl(user: { user_portrait?: string; user_portrait_thumb?: string }): string {
  return user.user_portrait_thumb || user.user_portrait || '';
}

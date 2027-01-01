import { api } from '@/shared/api/client';
import type { Favorite, Page } from '@/shared/api/types';

export const fetchFavorites = (page: number, limit: number) =>
  api.get<Page<Favorite>>('v1.user/favs', { page, limit, ulog_type: 2 });

export const removeFavorites = (ids: number[]) =>
  api.del<null>('v1.user/ulog', { ids: ids.join(','), type: 2 });

/** 改昵称：后端 POST v1.user/index，字段 user_nick_name（1..32 字）。 */
export const updateNickname = (nickname: string) =>
  api.post<null>('v1.user/index', { user_nick_name: nickname });

/** 上传头像：后端会重新编码图片并同步写 account.avatar，返回 /uploads/avatar/u<id>.<ext>。 */
export const uploadAvatar = (file: File) =>
  api.upload<{ file: string }>('v1.upload/user', file);

import { describe, expect, it } from 'vitest';
import {
  avatarPreviewUrl,
  normalizeNickname,
  validateAvatarFile,
  validateNickname,
} from './profileModel';

describe('资料编辑校验', () => {
  it('昵称去掉首尾空白后要求非空且不超过 32 字', () => {
    expect(normalizeNickname('  风影  ')).toBe('风影');
    expect(validateNickname('  风影  ')).toBeNull();
    expect(validateNickname('   ')).toBe('昵称不能为空');
    expect(validateNickname('字'.repeat(32))).toBeNull();
    expect(validateNickname('字'.repeat(33))).toBe('昵称最多 32 个字');
  });

  it('头像只接受 2MB 以内的图片', () => {
    expect(validateAvatarFile({ type: 'image/png', size: 1024 })).toBeNull();
    expect(validateAvatarFile({ type: 'text/plain', size: 1024 })).toBe('头像必须是图片文件');
    expect(validateAvatarFile({ type: 'image/jpeg', size: 2 * 1024 * 1024 + 1 })).toBe('头像图片不能超过 2MB');
  });

  it('头像预览优先缩略图，缺失时回落原图', () => {
    expect(avatarPreviewUrl({ user_portrait: '/a.jpg', user_portrait_thumb: '/a_thumb.jpg' })).toBe('/a_thumb.jpg');
    expect(avatarPreviewUrl({ user_portrait: '/a.jpg', user_portrait_thumb: '' })).toBe('/a.jpg');
    expect(avatarPreviewUrl({})).toBe('');
  });
});

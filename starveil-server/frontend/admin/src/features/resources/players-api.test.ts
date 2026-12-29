/**
 * 播放器页的新增 / 删除请求链路。
 *
 * 后端 DELETE 路由曾漏登记，前端这边却一直按 `players/{id}` 发 DELETE；
 * 这里锁住两件事：新增表单的默认值能通过后端校验，删除确实走
 * DELETE /admin/api/players/{id} 并带 CSRF 头。
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from '@/lib/api';
import { RESOURCES, type ResourceConfig } from './schema';
import { initialForm, toBody } from './resource-utils';

function players(): ResourceConfig {
  const cfg = RESOURCES.players;
  if (!cfg) throw new Error('缺少播放器资源配置');
  return cfg;
}

type Captured = { url: string; method: string; headers: Headers };

function stubFetch(): Captured[] {
  const calls: Captured[] = [];
  vi.stubGlobal('fetch', async (url: string, init: RequestInit = {}) => {
    calls.push({
      url: String(url),
      method: String(init.method ?? 'GET'),
      headers: new Headers(init.headers),
    });
    return new Response(JSON.stringify({ code: 200, msg: 'ok', data: {} }), {
      headers: { 'Content-Type': 'application/json' },
    });
  });
  return calls;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('播放器页新增与删除', () => {
  it('新增表单默认值可以直接保存', () => {
    const form = initialForm(players());
    expect(form.status).toBe('published');
    expect(form.target).toBe('_self');
    expect(form.need_parse).toBe(0);

    const body = toBody(players(), { ...form, code: 'zz_new', show_name: '新线路', sort: '10' });
    expect(body.need_parse).toBe(0);
    expect(body.sort).toBe(10);
    expect(body.code).toBe('zz_new');
  });

  it('新增调用 POST players', async () => {
    const calls = stubFetch();
    vi.stubGlobal('document', { cookie: 'sf_csrf=tok' });

    await api.post('players', toBody(players(), { ...initialForm(players()), code: 'zz_new' }));

    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe('/admin/api/players');
    expect(calls[0]?.method).toBe('POST');
    expect(calls[0]?.headers.get('X-CSRF-Token')).toBe('tok');
  });

  it('删除调用 DELETE players/{id} 并带 CSRF 头', async () => {
    const calls = stubFetch();
    vi.stubGlobal('document', { cookie: 'sf_csrf=tok' });

    await api.del(`${players().endpoint}/21`);

    expect(calls).toHaveLength(1);
    expect(calls[0]?.url).toBe('/admin/api/players/21');
    expect(calls[0]?.method).toBe('DELETE');
    expect(calls[0]?.headers.get('X-CSRF-Token')).toBe('tok');
  });
});

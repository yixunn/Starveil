/**
 * fetchRows 的状态筛选：请求上真的带没带 status。
 *
 * 这层是「筛选控件 → 列表内容」的唯一接口，只测配置对象不够——
 * 空串是否被当成「全部」丢掉、显式档位是否压过 defaultFilter，
 * 只有看拼出来的 URL 才能确认。
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { RESOURCES, type ResourceConfig } from './schema';
import { exportUrl, fetchRows, toBody } from './resource-utils';

/** 把 fetch 换成一个只回空列表的桩，并把每次请求的 URL 记下来。 */
function stubFetch(): { urls: string[] } {
  const urls: string[] = [];
  vi.stubGlobal('fetch', async (url: string) => {
    urls.push(String(url));
    return new Response(JSON.stringify({ code: 200, msg: 'ok', data: { list: [], total: 0 } }), {
      headers: { 'Content-Type': 'application/json' },
    });
  });
  return { urls };
}

function cfgOf(key: string): ResourceConfig {
  const cfg = RESOURCES[key];
  if (!cfg) throw new Error(`缺少资源配置：${key}`);
  return cfg;
}

/** 取第一次请求里的查询参数。 */
function queryOf(urls: string[]): URLSearchParams {
  const first = urls[0];
  if (!first) throw new Error('没有发出请求');
  return new URL(first, 'http://localhost/').searchParams;
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('fetchRows 的状态筛选', () => {
  it('页面没传档位时回落到 defaultFilter：进页面只看待审', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('comments'), { page: 2, keyword: '' });
    const q = queryOf(urls);
    expect(q.get('status')).toBe('pending');
    expect(q.get('page')).toBe('2');
  });

  it('显式档位压过 defaultFilter（弹幕切到「正常」）', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('danmaku'), { page: 1, keyword: '', filter: { status: '1' } });
    expect(queryOf(urls).get('status')).toBe('1');
  });

  it('「全部」把空串丢掉，不再回落到待审：已通过 / 误拒的历史行才出得来', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('gbook'), { page: 1, keyword: '', filter: { status: '' } });
    expect(queryOf(urls).has('status')).toBe(false);
  });
});

describe('片库质量筛选与导出', () => {
  it('列表请求带 quality 档位，空档不发', async () => {
    const { urls } = stubFetch();
    await fetchRows(cfgOf('content'), { page: 1, keyword: '', filter: { quality: 'dead_line' } });
    expect(queryOf(urls).get('quality')).toBe('dead_line');

    const second = stubFetch();
    await fetchRows(cfgOf('content'), { page: 1, keyword: '', filter: { quality: '' } });
    expect(queryOf(second.urls).has('quality')).toBe(false);
  });

  it('导出链接带上当前搜索词与质量筛选，避免导出全库', () => {
    const url = exportUrl(cfgOf('content'), '斗破', 'no_blurb');
    expect(url).toContain('vods/export?');
    expect(url).toContain('wd=');
    expect(url).toContain('quality=no_blurb');
    expect(exportUrl(cfgOf('content'), '', '')).toMatch(/vods\/export$/);
  });
});

describe('toBody 的 ids 字段', () => {
  it('专题的 vod_ids 从逗号串转成 int 数组', () => {
    const body = toBody(cfgOf('topics'), {
      title: '专题',
      status: 'published',
      sort: '2',
      vod_ids: '473, 472，471 abc 0 -1',
    });
    expect(body.vod_ids).toEqual([473, 472, 471]);
    expect(body.sort).toBe(2);
    expect(body.status).toBe('published');
  });

  it('空字符串提交空数组，编辑时清空片单能生效', () => {
    expect(toBody(cfgOf('topics'), { title: 'x', vod_ids: '' }).vod_ids).toEqual([]);
  });

  it('回显的数组原样规范化', () => {
    expect(toBody(cfgOf('topics'), { title: 'x', vod_ids: [473, 0, 472] }).vod_ids).toEqual([473, 472]);
  });
});

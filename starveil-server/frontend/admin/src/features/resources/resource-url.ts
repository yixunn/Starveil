import { useEffect } from 'react';

export type ResourceUrlState = { page: number; search: string; status: string | null };

/** 列表的搜索词、筛选档位与页码写进地址栏，刷新/后退回来还能落在同一视图。 */
export function readResourceUrlState(filterKey = 'status'): ResourceUrlState {
  if (typeof window === 'undefined') return { page: 1, search: '', status: null };
  const params = new URLSearchParams(window.location.search);
  const rawPage = Number(params.get('page'));
  return {
    page: Number.isInteger(rawPage) && rawPage > 0 ? rawPage : 1,
    search: (params.get('wd') ?? '').slice(0, 80),
    status: params.has(filterKey) ? (params.get(filterKey) ?? '') : null,
  };
}

/** 把当前列表视图同步回地址栏；只做 replaceState，不触发路由跳转。 */
export function useSyncResourceUrl({
  page,
  search,
  status,
  defaultStatus,
  hasFilter,
  filterKey = 'status',
}: {
  page: number;
  search: string;
  status: string;
  defaultStatus: string;
  hasFilter: boolean;
  filterKey?: string;
}) {
  useEffect(() => {
    if (typeof window === 'undefined') return;
    const url = new URL(window.location.href);
    if (page > 1) url.searchParams.set('page', String(page));
    else url.searchParams.delete('page');
    const kw = search.trim();
    if (kw) url.searchParams.set('wd', kw);
    else url.searchParams.delete('wd');
    if (hasFilter && status !== defaultStatus) url.searchParams.set(filterKey, status);
    else url.searchParams.delete(filterKey);
    const next = url.pathname + url.search + url.hash;
    if (next !== window.location.pathname + window.location.search + window.location.hash) {
      window.history.replaceState(window.history.state, '', next);
    }
  }, [page, search, status, defaultStatus, hasFilter, filterKey]);
}

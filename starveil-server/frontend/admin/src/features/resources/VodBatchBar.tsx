/**
 * 片库批量操作按钮：批量上架 / 下架 / 移动分类。
 *
 * 勾选行后出现在 ReviewBar 里，和「批量删除」同一行。所有动作走同一个
 * `vods/batch-update {ids, status?, category_id?}`——前端有按钮、后端有路由，
 * 两边由 schema 的 batchOps.path 对齐。
 */
import { useMemo, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { invalidateCategoriesCache, useCategoriesLite } from '@/lib/use-categories';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/components/ui/Toast';
import { Modal } from '@/components/ui/Modal';
import { Select } from '@/components/ui/Select';
import type { BatchOpsConfig } from './schema';

export function VodBatchBar({
  ops,
  ids,
  onDone,
}: {
  ops: BatchOpsConfig;
  ids: number[];
  onDone: () => void | Promise<void>;
}) {
  const confirm = useConfirm();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [moveOpen, setMoveOpen] = useState(false);
  const [categoryValue, setCategoryValue] = useState('');
  const { data: cats = [] } = useCategoriesLite();
  const options = useMemo(() => {
    const byID = new Map(cats.map((c) => [c.id, c]));
    return cats
      .filter((c) => c.id > 0)
      .map((c) => {
        const parent = c.parent_id ? byID.get(c.parent_id) : undefined;
        return { value: String(c.id), label: parent ? `${parent.name} / ${c.name}` : c.name };
      });
  }, [cats]);

  async function applyStatus(status: string, label: string) {
    if (busy || ids.length === 0) return;
    const ok = await confirm({
      title: `把选中的 ${ids.length} ${ops.noun ?? '条记录'}设为「${label}」？`,
      okText: label,
      danger: status === 'offline',
    });
    if (!ok) return;
    setBusy(true);
    try {
      const data = await api.post<{ applied?: number }>(ops.path, { ids, status });
      toast.success(`批量${label}成功：${data.applied ?? ids.length} 项`);
      await onDone();
    } catch (err) {
      toast.error(errorText(err, `批量${label}失败，请重试`));
    } finally {
      setBusy(false);
    }
  }

  async function applyCategory() {
    const categoryID = Number(categoryValue);
    if (busy || ids.length === 0 || categoryID <= 0) return;
    setBusy(true);
    try {
      const data = await api.post<{ applied?: number }>(ops.path, { ids, category_id: categoryID });
      toast.success(`已移动 ${data.applied ?? ids.length} 项到新分类`);
      setMoveOpen(false);
      setCategoryValue('');
      await invalidateCategoriesCache(queryClient);
      await onDone();
    } catch (err) {
      toast.error(errorText(err, '移动分类失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      {ops.statuses.map((s) => (
        <button
          key={s.status}
          type="button"
          className={`btn btn-sm ${s.status === 'offline' ? 'btn-danger-quiet' : 'btn-primary'}`}
          disabled={busy || ids.length === 0}
          aria-label={`批量${s.label}，共 ${ids.length} 项`}
          onClick={() => void applyStatus(s.status, s.label)}
        >
          批量{s.label}
        </button>
      ))}
      {ops.allowCategoryMove ? (
        <button
          type="button"
          className="btn btn-ghost btn-sm"
          disabled={busy || ids.length === 0}
          aria-label={`移动分类，共 ${ids.length} 项`}
          onClick={() => setMoveOpen(true)}
        >
          移动分类
        </button>
      ) : null}

      <Modal
        open={moveOpen}
        onClose={() => setMoveOpen(false)}
        title={`移动分类 · 已选 ${ids.length} 部影片`}
        size="md"
        height="auto"
        footer={
          <>
            <span className="flex-1" />
            <button type="button" className="btn btn-ghost" onClick={() => setMoveOpen(false)}>
              取消
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={busy || Number(categoryValue) <= 0}
              onClick={() => void applyCategory()}
            >
              {busy ? '处理中…' : '移动'}
            </button>
          </>
        }
      >
        <div className="flex flex-col gap-3 p-4">
          <Select
            value={categoryValue}
            options={[{ value: '', label: '选择目标分类' }, ...options]}
            onChange={setCategoryValue}
            ariaLabel="目标分类"
          />
          <p className="text-xs text-fg3">只改归属分类，不动状态与排序；保存后列表立即刷新。</p>
        </div>
      </Modal>
    </>
  );
}

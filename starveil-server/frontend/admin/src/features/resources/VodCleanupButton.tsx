/**
 * 资源级一键维护动作：片库的「清理死线路」。
 *
 * 自己带确认弹窗、请求与结果提示，工具条只负责按位置渲染，
 * 免得 ResourcePage（已贴行数上限）为这一颗按钮再挂一套状态。
 */
import { useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/components/ui/Toast';
import type { CleanupConfig } from './schema';

export function VodCleanupButton({ cleanup }: { cleanup: CleanupConfig }) {
  const confirm = useConfirm();
  const toast = useToast();
  const queryClient = useQueryClient();
  const [busy, setBusy] = useState(false);

  async function run() {
    if (busy) return;
    const ok = await confirm({
      title: cleanup.confirm,
      okText: cleanup.label,
      danger: cleanup.danger ?? true,
    });
    if (!ok) return;
    setBusy(true);
    try {
      const data = await api.post<Record<string, number>>(cleanup.path, {});
      toast.success(cleanup.success ? cleanup.success(data ?? {}) : `${cleanup.label}成功`);
      await queryClient.invalidateQueries({ queryKey: ['resource'] });
    } catch (err) {
      toast.error(errorText(err, `${cleanup.label}失败，请重试`));
    } finally {
      setBusy(false);
    }
  }

  return (
    <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void run()}>
      {busy ? '处理中…' : cleanup.label}
    </button>
  );
}

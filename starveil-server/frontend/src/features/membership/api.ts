import { api } from '@/shared/api/client';
import type {
  BuyCardResult,
  MemberGroup,
  MemberGroupCatalog,
  MemberPlan,
  OrderCreate,
  OrderStatus,
  PayChannel,
} from '@/shared/api/types';
import { splitCardCode } from './card';

export const fetchMemberCatalog = () => api.get<MemberGroupCatalog>('v1.user/groups');
export const fetchPayChannels = () => api.get<{ list: PayChannel[] }>('v1.user/payChannels');

/** payTip 的提示文案在响应壳 msg 里，data 只有 url，因此必须保留整个壳。 */
export async function fetchPayTip(): Promise<{ hint: string; url: string }> {
  const envelope = await api.getEnvelope<{ url: string }>('v1.user/payTip');
  return { hint: envelope.msg, url: envelope.data?.url ?? '' };
}

export const createOrder = (planId: number, payment: string, price: string) =>
  api.post<OrderCreate>('v1.user/order', { plan_id: planId, payment, price });

export const fetchOrderStatus = (orderCode: string) =>
  api.get<OrderStatus>('v1.user/order', { order_code: orderCode });

export const redeemPlan = (planId: number) => api.post<{ msg: string }>('v1.user/redeemPlan', { plan_id: planId });

export const redeemCard = (raw: string) => {
  const { cardNo, cardPwd } = splitCardCode(raw);
  return api.post<BuyCardResult>('v1.user/buy', { card_no: cardNo, card_pwd: cardPwd });
};

/**
 * 后端只认组 "3" 的 VIP 价目表；没有时退回第一个有套餐的组。
 *
 * 注意 VIP 组本身通常存在但 plans 可能为空数组，所以不能只看组在不在，
 * 要看它有没有套餐，否则运营把套餐挂到别的组时前端永远显示「暂无套餐」。
 */
export function vipPlans(catalog: MemberGroupCatalog | undefined): MemberPlan[] {
  if (!catalog) return [];
  const vipPlans = catalog.list['3']?.plans ?? [];
  if (vipPlans.length > 0) return vipPlans;
  const groups: MemberGroup[] = Object.values(catalog.list);
  return groups.find((group) => (group.plans?.length ?? 0) > 0)?.plans ?? [];
}

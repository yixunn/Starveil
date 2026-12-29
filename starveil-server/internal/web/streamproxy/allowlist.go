package streamproxy

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// HostLoader 从后台数据读取允许代理的来源域名（如 vod_episode 里出现过的 host）。
type HostLoader func(ctx context.Context) ([]string, error)

// AllowList 是带 TTL 缓存的来源域名白名单。
//
// 片库可能有上万条剧集，每条请求都查表不现实；这里按固定周期刷新一次快照，
// 刷新失败时沿用上一份快照（宁可短暂放行已知来源，也不能因为一次 DB 抖动让全站不能播）。
type AllowList struct {
	static  map[string]struct{}
	load    HostLoader
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	hosts   map[string]struct{}
	expires time.Time
	flight  *allowFlight
}

type allowFlight struct {
	done  chan struct{}
	hosts map[string]struct{}
	err   error
}

// NewAllowList 构造白名单；static 是额外的显式域名（env 配置），load 为空时只用 static。
func NewAllowList(static []string, load HostLoader, ttl time.Duration) *AllowList {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	a := &AllowList{
		static: make(map[string]struct{}),
		load:   load,
		ttl:    ttl,
		now:    time.Now,
		hosts:  make(map[string]struct{}),
	}
	for _, raw := range static {
		if h := normalizeHost(raw); h != "" {
			a.static[h] = struct{}{}
		}
	}
	return a
}

// Allowed 报告目标 host 是否在白名单内：精确匹配，或目标是已登记主机的子域名。
func (a *AllowList) Allowed(ctx context.Context, host string) bool {
	if a == nil {
		return false
	}
	host = normalizeHost(host)
	if host == "" {
		return false
	}
	if _, ok := a.static[host]; ok {
		return true
	}
	for listed := range a.static {
		if hostMatches(host, listed) {
			return true
		}
	}
	if a.load == nil {
		return false
	}
	snapshot := a.snapshot(ctx)
	if _, ok := snapshot[host]; ok {
		return true
	}
	for listed := range snapshot {
		if hostMatches(host, listed) {
			return true
		}
	}
	return false
}

// snapshot 返回当前域名集合：未过期直接返回，过期则合并并发刷新。
func (a *AllowList) snapshot(ctx context.Context) map[string]struct{} {
	now := a.now()
	a.mu.Lock()
	if len(a.hosts) > 0 && now.Before(a.expires) {
		hosts := a.hosts
		a.mu.Unlock()
		return hosts
	}
	if a.flight != nil {
		f := a.flight
		a.mu.Unlock()
		select {
		case <-f.done:
			if f.err == nil && len(f.hosts) > 0 {
				return f.hosts
			}
		case <-ctx.Done():
		}
		a.mu.Lock()
		hosts := a.hosts
		a.mu.Unlock()
		return hosts
	}
	flight := &allowFlight{done: make(chan struct{})}
	a.flight = flight
	stale := a.hosts
	a.mu.Unlock()

	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	list, err := a.load(loadCtx)
	cancel()

	next := make(map[string]struct{}, len(list)+len(stale))
	for _, raw := range list {
		if h := normalizeHost(raw); h != "" {
			next[h] = struct{}{}
		}
	}
	a.mu.Lock()
	if err == nil && len(next) > 0 {
		a.hosts = next
		a.expires = a.now().Add(a.ttl)
		flight.hosts = next
	} else if err == nil {
		// 源表为空不是错误，但不要把旧快照清掉：可能只是采集正在跑/库暂时没数据。
		a.expires = a.now().Add(a.ttl)
		flight.hosts = stale
	} else {
		// 加载失败：沿用旧快照，稍后重试。
		a.expires = a.now().Add(allowRetryTTL)
		flight.err = err
		flight.hosts = stale
	}
	a.flight = nil
	a.mu.Unlock()
	close(flight.done)
	if flight.err == nil && len(flight.hosts) > 0 {
		return flight.hosts
	}
	return stale
}

const allowRetryTTL = 30 * time.Second

// normalizeHost 统一成小写、去掉末尾点与端口；非法输入返回空串。
func normalizeHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		return ""
	}
	if h, _, err := net.SplitHostPort(raw); err == nil {
		raw = h
	}
	raw = strings.TrimSuffix(strings.ToLower(raw), ".")
	if raw == "" || strings.ContainsAny(raw, " /\\") {
		return ""
	}
	return raw
}

// hostMatches 允许目标为已登记主机的子域名；IP 地址只做精确匹配。
func hostMatches(target, listed string) bool {
	if target == listed {
		return true
	}
	if net.ParseIP(listed) != nil {
		return false
	}
	return strings.HasSuffix(target, "."+listed)
}

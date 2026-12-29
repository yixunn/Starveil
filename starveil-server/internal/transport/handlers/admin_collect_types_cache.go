package handlers

import (
	"context"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
)

// 采集源分类（ac=list）是外网请求：源站慢、超时或抖动时每次打开绑定页都要重等一轮。
// 分类列表几乎不变，给成功结果做短时缓存，并把超时收到一次请求以内
// （自动模式 XML 失败会再打一次 JSON，原来最坏 40–60 秒）。
const (
	sourceTypesCacheTTL     = 5 * time.Minute
	sourceTypesFetchTimeout = 25 * time.Second
	sourceTypesCacheMax     = 64
)

type sourceTypesEntry struct {
	list    []collect.SourceType
	expires time.Time
}

type sourceTypesFlight struct {
	done chan struct{}
	list []collect.SourceType
	err  error
}

// sourceTypesCache 是带 singleflight 的成功结果短时缓存。
type sourceTypesCache struct {
	mu      sync.Mutex
	items   map[int]sourceTypesEntry
	flights map[int]*sourceTypesFlight
}

func newSourceTypesCache() *sourceTypesCache {
	return &sourceTypesCache{
		items:   make(map[int]sourceTypesEntry),
		flights: make(map[int]*sourceTypesFlight),
	}
}

// get 返回某采集源的分类列表：命中缓存直接回；并发的同源请求合并成一次外网拉取。
// 失败不缓存，调用方下次会重新尝试。
func (c *sourceTypesCache) get(
	ctx context.Context,
	sourceID int,
	load func(context.Context) ([]collect.SourceType, error),
) ([]collect.SourceType, error) {
	now := time.Now()
	c.mu.Lock()
	if entry, ok := c.items[sourceID]; ok && now.Before(entry.expires) {
		list := entry.list
		c.mu.Unlock()
		return list, nil
	}
	if flight, ok := c.flights[sourceID]; ok {
		c.mu.Unlock()
		select {
		case <-flight.done:
			return flight.list, flight.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	flight := &sourceTypesFlight{done: make(chan struct{})}
	c.flights[sourceID] = flight
	c.mu.Unlock()

	fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sourceTypesFetchTimeout)
	list, err := load(fetchCtx)
	cancel()

	c.mu.Lock()
	if err == nil && len(list) > 0 {
		c.storeLocked(sourceID, list, time.Now())
	}
	flight.list, flight.err = list, err
	delete(c.flights, sourceID)
	close(flight.done)
	c.mu.Unlock()
	return list, err
}

// storeLocked 写入一条缓存；满时先清过期项，再满了淘汰任意一条（采集源数量很少）。
func (c *sourceTypesCache) storeLocked(sourceID int, list []collect.SourceType, now time.Time) {
	if len(c.items) >= sourceTypesCacheMax {
		for id, entry := range c.items {
			if !now.Before(entry.expires) {
				delete(c.items, id)
			}
		}
	}
	for len(c.items) >= sourceTypesCacheMax {
		for id := range c.items {
			delete(c.items, id)
			break
		}
	}
	c.items[sourceID] = sourceTypesEntry{list: list, expires: now.Add(sourceTypesCacheTTL)}
}

// invalidate 删除指定采集源的缓存（地址/协议/附加参数改动或删除源时调用）。
func (c *sourceTypesCache) invalidate(sourceID int) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.items, sourceID)
	c.mu.Unlock()
}

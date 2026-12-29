package mysql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
)

var attemptFakeDriverSeq atomic.Int64

type attemptFakeState struct {
	lastFailed driver.Value
	queries    []string
}

type attemptFakeDriver struct{ state *attemptFakeState }

func (d *attemptFakeDriver) Open(string) (driver.Conn, error) {
	return &attemptFakeConn{state: d.state}, nil
}

type attemptFakeConn struct{ state *attemptFakeState }

func (c *attemptFakeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}

func (c *attemptFakeConn) Close() error { return nil }

func (c *attemptFakeConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not implemented")
}

func (c *attemptFakeConn) QueryContext(
	_ context.Context, query string, _ []driver.NamedValue,
) (driver.Rows, error) {
	c.state.queries = append(c.state.queries, query)
	// 真实 MySQL 里 MAX(datetime) 的列类型是字符串，没有 CAST 时 driver 不会
	// 解析成 time.Time，Scan 会报 unsupported Scan；这里用查询文本卡住该回归。
	if !strings.Contains(query, "CAST(MAX(CASE WHEN succeeded = 0 THEN created_at END) AS DATETIME)") {
		return nil, fmt.Errorf("last_failed_at 未 CAST 成 DATETIME: %s", query)
	}
	return &attemptFakeRows{lastFailed: c.state.lastFailed}, nil
}

type attemptFakeRows struct {
	lastFailed driver.Value
	done       bool
}

func (r *attemptFakeRows) Columns() []string {
	return []string{"total", "failed", "last_failed_at"}
}

func (r *attemptFakeRows) Close() error { return nil }

func (r *attemptFakeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = int64(3)
	dest[1] = int64(2)
	dest[2] = r.lastFailed
	return nil
}

func TestAttemptStatParsesLastFailedAt(t *testing.T) {
	failedAt := time.Date(2026, 12, 29, 2, 55, 22, 0, time.Local)
	for _, tc := range []struct {
		name       string
		lastFailed driver.Value
		wantValid  bool
	}{
		{name: "有失败记录", lastFailed: failedAt, wantValid: true},
		{name: "无失败记录", lastFailed: nil, wantValid: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &attemptFakeState{lastFailed: tc.lastFailed}
			driverName := fmt.Sprintf("starveil-attempt-%d", attemptFakeDriverSeq.Add(1))
			sql.Register(driverName, &attemptFakeDriver{state: state})
			db, err := sql.Open(driverName, "")
			if err != nil {
				t.Fatalf("open fake db: %v", err)
			}
			defer func() { _ = db.Close() }()

			store := NewAttemptStore(&DB{db: db})
			stat, err := store.AttemptStat(context.Background(),
				ratelimit.Key{Scope: "login_ip", Subject: "1.2.3.4"}, time.Now().Add(-time.Hour))
			if err != nil {
				t.Fatalf("AttemptStat error: %v", err)
			}
			if stat.Total != 3 || stat.Failed != 2 {
				t.Fatalf("计数不对: %+v", stat)
			}
			if stat.LastFailedAt.IsZero() == tc.wantValid {
				t.Fatalf("LastFailedAt 不对: %v (wantValid=%v)", stat.LastFailedAt, tc.wantValid)
			}
			if tc.wantValid && !stat.LastFailedAt.Equal(failedAt) {
				t.Fatalf("LastFailedAt=%v want %v", stat.LastFailedAt, failedAt)
			}
			if len(state.queries) != 1 {
				t.Fatalf("查询次数不对: %d", len(state.queries))
			}
		})
	}
}

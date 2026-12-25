package migrate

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
)

var fakeLockDriverSeq atomic.Int64

type fakeLockState struct {
	acquireResult driver.Value
	calls         []string
}

type fakeLockDriver struct{ state *fakeLockState }

func (d *fakeLockDriver) Open(string) (driver.Conn, error) {
	return &fakeLockConn{state: d.state}, nil
}

type fakeLockConn struct{ state *fakeLockState }

func (c *fakeLockConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}

func (c *fakeLockConn) Close() error { return nil }

func (c *fakeLockConn) Begin() (driver.Tx, error) {
	return nil, errors.New("not implemented")
}

func (c *fakeLockConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.state.calls = append(c.state.calls, query)
	switch {
	case strings.HasPrefix(query, "SELECT GET_LOCK"):
		return &fakeLockRows{value: c.state.acquireResult}, nil
	case strings.HasPrefix(query, "SELECT RELEASE_LOCK"):
		return &fakeLockRows{value: int64(1)}, nil
	default:
		return nil, fmt.Errorf("unexpected query: %s", query)
	}
}

type fakeLockRows struct {
	value driver.Value
	done  bool
}

func (r *fakeLockRows) Columns() []string { return []string{"result"} }
func (r *fakeLockRows) Close() error      { return nil }

func (r *fakeLockRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.value
	return nil
}

func TestMigrationLockAcquireAndRelease(t *testing.T) {
	for _, tc := range []struct {
		name    string
		result  driver.Value
		wantErr bool
	}{
		{name: "acquired", result: int64(1)},
		{name: "held_by_other", result: int64(0), wantErr: true},
		{name: "null_result", result: nil, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := &fakeLockState{acquireResult: tc.result}
			driverName := fmt.Sprintf("starveil-migrate-lock-%d", fakeLockDriverSeq.Add(1))
			sql.Register(driverName, &fakeLockDriver{state: state})
			db, err := sql.Open(driverName, "")
			if err != nil {
				t.Fatalf("open fake db: %v", err)
			}
			defer func() { _ = db.Close() }()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatalf("get dedicated conn: %v", err)
			}
			defer func() { _ = conn.Close() }()

			err = acquireMigrationLock(context.Background(), conn)
			if (err != nil) != tc.wantErr {
				t.Fatalf("acquire error=%v wantErr=%v", err, tc.wantErr)
			}
			if !tc.wantErr {
				releaseMigrationLock(conn)
			}
			wantCalls := 1
			if !tc.wantErr {
				wantCalls = 2
			}
			if len(state.calls) != wantCalls {
				t.Fatalf("got %d SQL calls, want %d: %v", len(state.calls), wantCalls, state.calls)
			}
			if !strings.HasPrefix(state.calls[0], "SELECT GET_LOCK") {
				t.Fatalf("first call was not GET_LOCK: %q", state.calls[0])
			}
			if !tc.wantErr && !strings.HasPrefix(state.calls[1], "SELECT RELEASE_LOCK") {
				t.Fatalf("second call was not RELEASE_LOCK: %q", state.calls[1])
			}
		})
	}
}

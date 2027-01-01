package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// AdminBatchUpdateVods 批量改影片状态/分类；status 为空或 categoryID<=0 表示不改该项。
//
// 只更新未软删的行，返回实际命中的行数。条件列与 SET 片段都是常量，值全部走占位符。
func (r *AdminOpsRepo) AdminBatchUpdateVods(
	ctx context.Context, ids []int, status string, categoryID int,
) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	sets := make([]string, 0, 2)
	args := make([]any, 0, len(ids)+2)
	if status != "" {
		sets = append(sets, "status = ?")
		args = append(args, status)
	}
	if categoryID > 0 {
		sets = append(sets, "category_id = ?")
		args = append(args, categoryID)
	}
	if len(sets) == 0 {
		return 0, nil
	}
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // 列名来自固定常量片段，值全部走占位符
	sqlText := "UPDATE vod SET " + strings.Join(sets, ", ") +
		", updated_at = NOW(3) WHERE deleted_at IS NULL AND id IN (" + placeholders(len(ids)) + ")"
	res, err := r.db.db.ExecContext(ctx, sqlText, args...)
	if err != nil {
		return 0, fmt.Errorf("mysql: 批量更新影片失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取批量更新行数失败: %w", err)
	}
	return int(n), nil
}

// AdminCategoryExists 判断分类是否存在（批量移动分类前的目标校验）。
func (r *AdminOpsRepo) AdminCategoryExists(ctx context.Context, id int) (bool, error) {
	var ok bool
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM category WHERE id = ?)", id).Scan(&ok); err != nil {
		return false, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	return ok, nil
}

// DeadLineCleanupResult 是一次死线路清理的结果。
type DeadLineCleanupResult struct {
	Lines          int `json:"lines"`
	Episodes       int `json:"episodes"`
	VodsOffline    int `json:"vods_offline"`
	VodsRenumbered int `json:"vods_renumbered"`
}

// deadLine 是待清理的一条线路定位。
type deadLine struct {
	vodID int
	sid   int
}

// AdminCleanupDeadLines 一键清理死线路：
//
//  1. 删除「已退役」或「没有任何 ready 剧集」的线路（连带其剧集）；
//  2. 剩余线路 sid 出现空洞的作品做稠密重排（复用 renumberTx，同时同步续播与弹幕）；
//  3. 清理后一条线路都不剩的作品软删并置离线（与 STAR-28 手工清理口径一致）。
//
// 整体一个事务；死线路的定义与 adminVodQualityCond 的 dead_line 保持同一口径。
func (r *AdminOpsRepo) AdminCleanupDeadLines(ctx context.Context) (DeadLineCleanupResult, error) {
	var out DeadLineCleanupResult
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return out, fmt.Errorf("mysql: 开启死线路清理事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	dead, err := deadLinesTx(ctx, tx)
	if err != nil {
		return out, err
	}
	if len(dead) == 0 {
		return out, nil
	}

	affected := make(map[int]struct{}, len(dead))
	for _, dl := range dead {
		res, err := tx.ExecContext(ctx,
			"DELETE FROM vod_episode WHERE vod_id = ? AND source_index = ?", dl.vodID, dl.sid)
		if err != nil {
			return out, fmt.Errorf("mysql: 删除死线路剧集失败: %w", err)
		}
		if n, err := res.RowsAffected(); err == nil {
			out.Episodes += int(n)
		}
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM vod_line WHERE vod_id = ? AND sid = ?", dl.vodID, dl.sid); err != nil {
			return out, fmt.Errorf("mysql: 删除死线路失败: %w", err)
		}
		out.Lines++
		affected[dl.vodID] = struct{}{}
	}

	vodIDs := make([]int, 0, len(affected))
	for id := range affected {
		vodIDs = append(vodIDs, id)
	}
	sort.Ints(vodIDs)
	for _, vodID := range vodIDs {
		if err := settleCleanedVod(ctx, tx, vodID, &out); err != nil {
			return out, err
		}
	}

	if err := tx.Commit(); err != nil {
		return out, fmt.Errorf("mysql: 提交死线路清理失败: %w", err)
	}
	return out, nil
}

// deadLinesTx 找出所有存活作品里的死线路。
func deadLinesTx(ctx context.Context, tx *sql.Tx) ([]deadLine, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT l.vod_id, l.sid FROM vod_line l
JOIN vod v ON v.id = l.vod_id AND v.deleted_at IS NULL
WHERE l.status = 'retired'
   OR NOT EXISTS (SELECT 1 FROM vod_episode e
                  WHERE e.vod_id = l.vod_id AND e.source_index = l.sid AND e.status = 'ready')`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询死线路失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []deadLine
	for rows.Next() {
		var dl deadLine
		if err := rows.Scan(&dl.vodID, &dl.sid); err != nil {
			return nil, fmt.Errorf("mysql: 扫描死线路失败: %w", err)
		}
		out = append(out, dl)
	}
	return out, rows.Err()
}

// settleCleanedVod 处理清理完死线路的单部作品：无线路则软删，sid 有洞则重排。
func settleCleanedVod(ctx context.Context, tx *sql.Tx, vodID int, out *DeadLineCleanupResult) error {
	var lines, episodes int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod_line WHERE vod_id = ?", vodID).Scan(&lines); err != nil {
		return fmt.Errorf("mysql: 统计剩余线路失败: %w", err)
	}
	if lines == 0 {
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM vod_episode WHERE vod_id = ?", vodID).Scan(&episodes); err != nil {
			return fmt.Errorf("mysql: 统计剩余剧集失败: %w", err)
		}
		if episodes > 0 {
			return nil
		}
		res, err := tx.ExecContext(ctx,
			"UPDATE vod SET status = 'offline', deleted_at = NOW(3) WHERE id = ? AND deleted_at IS NULL", vodID)
		if err != nil {
			return fmt.Errorf("mysql: 下架无线路影片失败: %w", err)
		}
		if n, err := res.RowsAffected(); err == nil {
			out.VodsOffline += int(n)
		}
		return nil
	}
	res, err := renumberTx(ctx, tx, vodID)
	if err != nil {
		if errors.Is(err, ErrAlreadyDense) {
			return nil
		}
		return err
	}
	if res.Moved > 0 {
		out.VodsRenumbered++
	}
	return nil
}

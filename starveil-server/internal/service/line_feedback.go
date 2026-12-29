package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 同一身份对同一集同一线路的去重窗口：失败上报会把线路置 broken（全站生效），
// 没去重时单个匿名 IP 三次上报就能把任意一集打坏。去重后需要至少三个不同身份。
const (
	lineFeedbackDedupeWindow = 24 * time.Hour
	scopeLineFeedbackTarget  ratelimit.Scope = "line_feedback_target"
)

// ReportLineFailure 记录客户端的一次播放失败。
//
// 只做计数与阈值置 broken：真正的换线路由客户端按 playUrl 的 lines 完成，
// 服务端不猜播放器错误；连续失败到阈值后，详情/播放接口自然不再优先下发这条线路。
func (s *AccountService) ReportLineFailure(ctx context.Context, accountID int64, ip string,
	vodID, sid, nid int) (mysql.EpisodeFailure, error) {
	if vodID <= 0 || sid < 0 || nid <= 0 {
		return mysql.EpisodeFailure{}, ErrWeakInput
	}
	if err := s.cool.Cool(ctx, scopeCooldownLineFeedback, accountID, ip); err != nil {
		return mysql.EpisodeFailure{}, err
	}
	if s.lineFeedbackDuplicate(ctx, accountID, ip, vodID, sid, nid) {
		return mysql.EpisodeFailure{Status: "already_reported"}, nil
	}
	out, err := s.repo.ReportLineFailure(ctx, vodID, sid, nid)
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.EpisodeFailure{}, ErrOrderNotFound
	}
	if err != nil {
		return mysql.EpisodeFailure{}, err
	}
	return out, nil
}

// lineFeedbackDuplicate 判断同一身份当天是否已上报过这一集这条线路。
func (s *AccountService) lineFeedbackDuplicate(ctx context.Context,
	accountID int64, ip string, vodID, sid, nid int) bool {
	if s.guard == nil || !s.guard.Ready() {
		return false
	}
	who := "ip:" + strings.TrimSpace(ip)
	if who == "ip:" {
		who = "ip:unknown"
	}
	if accountID > 0 {
		who = "user:" + strconv.FormatInt(accountID, 10)
	}
	rules := []ratelimit.Rule{{
		Key: ratelimit.Key{
			Scope:   scopeLineFeedbackTarget,
			Subject: fmt.Sprintf("%s:vod:%d:sid:%d:nid:%d", who, vodID, sid, nid),
		},
		Policy: ratelimit.Policy{Limit: 1, Window: lineFeedbackDedupeWindow},
	}}
	wait, err := s.guard.Allow(ctx, rules...)
	if err != nil {
		return false
	}
	if wait > 0 {
		return true
	}
	s.guard.Count(ctx, rules...)
	return false
}

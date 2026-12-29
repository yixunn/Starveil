package collect

import (
	"regexp"
	"strconv"
	"strings"
)

// 片长的最大可信值（秒）：24 小时。超过它基本是源站写错单位（把秒当月/分），
// 宁可当作「不可得」返回 0，也不把离谱数字落进 duration_seconds。
const maxDurationSeconds = 24 * 3600

// 匹配带单位的时长片段：数字 + 可选单位（中文/英文大小写）。
var durationPartRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(小时|时|hours?|hrs?|h|分钟|分|minutes?|mins?|m|秒钟|秒|seconds?|secs?|s)?`)

// parseDurationSeconds 把源站的 vod_duration 转成秒；认不出来返回 0（不可得）。
//
// 各家源站格式不统一：暴风写 "93分钟" / "45分钟"，也有源写 "1小时30分钟"、
// "01:30:00" 或裸数字（苹果CMS 习惯是分钟）。解析不出来的、为 0 的、超过 24 小时的
// 一律返回 0，调用方据此保留原标题或落 NULL，不编造片长。
func parseDurationSeconds(raw string) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == '：':
			return ':'
		case r == '．':
			return '.'
		default:
			return r
		}
	}, s)

	if strings.Contains(s, ":") {
		return parseColonDuration(s)
	}
	return parseUnitDuration(s)
}

// parseColonDuration 解析 HH:MM:SS / MM:SS。
func parseColonDuration(s string) int {
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	total := 0
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	return clampDuration(total)
}

// parseUnitDuration 解析 "93分钟" / "1小时30分钟" / "45m" / 裸数字。
func parseUnitDuration(s string) int {
	matches := durationPartRe.FindAllStringSubmatch(s, -1)
	if len(matches) == 0 {
		return 0
	}
	total := 0.0
	sawUnit := false
	bare := 0.0
	for _, m := range matches {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			continue
		}
		unit := strings.ToLower(strings.TrimSpace(m[2]))
		if unit == "" {
			bare = v
			continue
		}
		sawUnit = true
		switch unit {
		case "小时", "时", "hour", "hours", "hr", "hrs", "h":
			total += v * 3600
		case "分钟", "分", "minute", "minutes", "min", "mins", "m":
			total += v * 60
		case "秒钟", "秒", "second", "seconds", "sec", "secs", "s":
			total += v
		}
	}
	if !sawUnit {
		// 裸数字：苹果CMS 的 vod_duration 通常是分钟数；大于 600 时更像是秒。
		if bare <= 0 {
			return 0
		}
		if bare <= 600 {
			total = bare * 60
		} else {
			total = bare
		}
	}
	return clampDuration(int(total + 0.5))
}

func clampDuration(sec int) int {
	if sec <= 0 || sec > maxDurationSeconds {
		return 0
	}
	return sec
}

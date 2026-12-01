package sysconfig

import "strconv"

// parseInt64 是 strconv.ParseInt 的布尔包装（错误不作为错误向上传，调用方给统一文案）。
func parseInt64(value string) (int64, bool) {
	number, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, false
	}
	return number, true
}

// parsePort 校验端口号（1–65535）。
func parsePort(value string) (int64, bool) {
	port, ok := parseInt64(value)
	if !ok || port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

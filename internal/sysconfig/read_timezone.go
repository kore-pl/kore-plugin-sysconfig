package sysconfig

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 本文件读时区与 NTP 同步状态。
//
// 读法（零外部命令、零 root）：
//   - 时区：/etc/localtime 是 /usr/share/zoneinfo/<Area>/<City> 的软链 → 取相对路径；
//     不是软链时读 /etc/timezone（Debian 系）；都没有则用 Go 运行时当前 Location 名。
//   - NTP：systemd 的 /run/systemd/timesync/synchronized 存在=已同步；
//     再探测 chronyd/ntpd 进程名与配置，给出服务名。三态如实报告，不猜。

// timezoneAllowlist 是**白名单 IANA 时区**：只收录常用时区，避免用户把系统设成
// 冷门时区后本地时间错乱。不在表内的时区 set 一律拒绝（fail-closed）。
var timezoneAllowlist = []string{
	"UTC",
	"Asia/Shanghai", "Asia/Hong_Kong", "Asia/Taipei", "Asia/Singapore",
	"Asia/Tokyo", "Asia/Seoul", "Asia/Bangkok", "Asia/Kolkata", "Asia/Dubai",
	"Europe/London", "Europe/Paris", "Europe/Berlin", "Europe/Moscow",
	"Europe/Amsterdam", "Europe/Madrid", "Europe/Rome", "Europe/Warsaw",
	"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles",
	"America/Sao_Paulo", "America/Mexico_City", "America/Toronto",
	"Australia/Sydney", "Australia/Perth", "Pacific/Auckland",
	"Africa/Cairo", "Africa/Johannesburg",
}

// timezoneAllowSet 是白名单的索引视图。
var timezoneAllowSet = func() map[string]struct{} {
	set := make(map[string]struct{}, len(timezoneAllowlist))
	for _, zone := range timezoneAllowlist {
		set[zone] = struct{}{}
	}
	return set
}()

// resolveTimezone 推断当前时区名。
func resolveTimezone(root string) string {
	// 1) /etc/localtime 软链（systemd 与多数发行版的安装结果）。
	if target, err := os.Readlink(root + "etc/localtime"); err == nil {
		if name := timezoneFromZoneinfoPath(target); name != "" {
			return name
		}
	}
	// 2) /etc/timezone 纯文本（Debian 系）。
	if name := readTrim(root + "etc/timezone"); name != "" {
		if _, ok := timezoneAllowSet[name]; ok {
			return name
		}
		return name
	}
	// 3) 运行时 Location 名（兜底：容器里 /etc/localtime 可能是拷贝而非软链）。
	if name := time.Now().Location().String(); name != "" && name != "Local" {
		return name
	}
	return "UTC"
}

// timezoneFromZoneinfoPath 从 /usr/share/zoneinfo/Area/City 里取 Area/City。
func timezoneFromZoneinfoPath(target string) string {
	const marker = "zoneinfo/"
	idx := strings.LastIndex(target, marker)
	if idx < 0 {
		return ""
	}
	name := filepath.ToSlash(target[idx+len(marker):])
	if name == "" || strings.HasPrefix(name, ".") {
		return ""
	}
	// 拒绝 zoneinfo 目录里的元数据文件。
	for _, skip := range []string{"posix/", "right/", "posixrules", "localtime", "zone.tab", "zone1970.tab"} {
		if strings.HasPrefix(name, skip) || name == skip {
			return ""
		}
	}
	return name
}

// detectNTPService 探测 NTP 服务名；空串表示未发现。
func detectNTPService(root string) string {
	// systemd-timesyncd 的运行时目录存在即认为在用（不同发行版路径一致）。
	for _, candidate := range []string{
		"run/systemd/timesync", "var/lib/systemd/timesync", "etc/systemd/timesyncd.conf",
	} {
		if _, err := os.Stat(root + candidate); err == nil {
			return "systemd-timesyncd"
		}
	}
	for _, candidate := range []struct{ path, name string }{
		{"etc/chrony/chrony.conf", "chronyd"},
		{"etc/chrony.conf", "chronyd"},
		{"etc/ntp.conf", "ntpd"},
	} {
		if _, err := os.Stat(root + candidate.path); err == nil {
			return candidate.name
		}
	}
	return ""
}

// ntpSyncState 返回三态字符串：true / false / unknown。
//
// 只有拿到**明确信号**才给 true/false；没有信号一律 unknown，
// 不把"没探测到"说成"未同步"——那会让用户去修一个可能没坏的东西。
func ntpSyncState(root string) string {
	if _, err := os.Stat(root + "run/systemd/timesync/synchronized"); err == nil {
		return "true"
	}
	// systemd-timesyncd 未运行时该文件不存在；若能读到 timesyncd.conf 但没运行时信号，
	// 只能说"未知同步状态"（服务可能刚启动）。
	return "unknown"
}

// timezoneResult 组装时区读取结果。
func timezoneResult(root string) TimezoneResult {
	zone := resolveTimezone(root)
	now := time.Now()
	_, offsetSeconds := now.Zone()
	result := TimezoneResult{
		Timezone:        zone,
		LocalTime:       now.Format(time.RFC3339),
		UTCOffset:       formatUTCOffset(offsetSeconds),
		NTPSynchronized: ntpSyncState(root),
		NTPService:      detectNTPService(root),
		Timezones:       append([]string(nil), timezoneAllowlist...),
	}
	return result
}

// formatUTCOffset 把秒偏移格式化为 ±HH:MM。
func formatUTCOffset(seconds int) string {
	sign := "+"
	if seconds < 0 {
		sign = "-"
		seconds = -seconds
	}
	hours := seconds / 3600
	minutes := (seconds % 3600) / 60
	return sign + pad2(hours) + ":" + pad2(minutes)
}

// pad2 左补零到两位。
func pad2(value int) string {
	if value >= 10 {
		return string(rune('0'+value/10)) + string(rune('0'+value%10))
	}
	return "0" + string(rune('0'+value))
}

// validateTimezone 校验时区是否在 IANA 白名单内；返回空串表示合法。
func validateTimezone(zone string) string {
	if zone == "" {
		return "时区不能为空，请从列表中选择"
	}
	if _, ok := timezoneAllowSet[zone]; !ok {
		return "时区 " + zone + " 不在允许列表内，请从下拉列表中选择（如 Asia/Shanghai）"
	}
	return ""
}

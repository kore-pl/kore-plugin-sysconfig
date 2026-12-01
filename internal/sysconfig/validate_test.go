package sysconfig

import (
	"strings"
	"testing"
)

// TestValidateHostname 覆盖合法/非法主机名。
func TestValidateHostname(t *testing.T) {
	valid := []string{"web01", "web-01", "a.b.c", "app_internal", "x"}
	for _, name := range valid {
		if reason := validateHostname(name); reason != "" {
			t.Fatalf("%q 应合法，实际拒绝：%s", name, reason)
		}
	}
	invalid := map[string]string{
		"":                        "不能为空",
		"-leading":                "连字符",
		"trailing-":               "连字符",
		"a..b":                    "空段",
		"has space":               "只能包含字母",
		"has$dollar":              "只能包含字母",
		strings.Repeat("a", 64):   "每段不能超过 63",
		strings.Repeat("a.", 130): "超过 253",
	}
	for name, wantFragment := range invalid {
		reason := validateHostname(name)
		if reason == "" {
			t.Fatalf("%q 应被拒绝", name)
		}
		if !strings.Contains(reason, wantFragment) {
			t.Fatalf("%q 的拒绝原因 %q 未包含 %q", name, reason, wantFragment)
		}
	}
}

// TestValidateStaticHostname 校验 hostnamectl 的额外约束（无点、≤64、无首尾下划线）。
func TestValidateStaticHostname(t *testing.T) {
	if reason := validateStaticHostname("kore-host"); reason != "" {
		t.Fatalf("合法静态名被拒：%s", reason)
	}
	if reason := validateStaticHostname("app.example.com"); !strings.Contains(reason, "不能含点") {
		t.Fatalf("带点名应因含点被拒，实际：%s", reason)
	}
	// 65 个 a 先被「每段 ≤63」拦下（单标签即整段），这是正确的拒绝顺序。
	if reason := validateStaticHostname(strings.Repeat("a", 65)); reason == "" {
		t.Fatal("超长静态名应被拒绝")
	}
	if reason := validateStaticHostname("_under"); !strings.Contains(reason, "下划线") {
		t.Fatalf("首下划线应被拒，实际：%s", reason)
	}
}

// TestParseHosts 校验 /etc/hosts 解析：注释、空行、受控块、非法 IP。
func TestParseHosts(t *testing.T) {
	content := "# 头部注释\n" +
		"127.0.0.1\tlocalhost\n" +
		"\n" +
		"::1     ip6-localhost ip6-loopback\n" +
		"10.0.0.5 db.internal  # 数据库\n" +
		"not-an-ip broken.host\n" +
		"# >>> kore-sysconfig >>>\n" +
		"192.168.1.10\tapp.internal app\n" +
		"# <<< kore-sysconfig <<<\n"

	entries, managed := parseHosts(content)
	// 5 行有效（含非法 IP 那行也保留，便于用户看见）
	if len(entries) != 5 {
		t.Fatalf("条目数=%d，期望 5：%+v", len(entries), entries)
	}
	if managed != 1 {
		t.Fatalf("受控块条目=%d，期望 1", managed)
	}
	// 行尾注释
	if entries[2].Comment != "数据库" {
		t.Fatalf("行尾注释=%q", entries[2].Comment)
	}
	if len(entries[2].Hostnames) != 1 || entries[2].Hostnames[0] != "db.internal" {
		t.Fatalf("主机名解析=%v", entries[2].Hostnames)
	}
	// 非法 IP：保留行号、Hostnames 为空、注释说明原因
	if entries[3].Hostnames != nil {
		t.Fatalf("非法 IP 不应有主机名：%v", entries[3].Hostnames)
	}
	if !strings.Contains(entries[3].Comment, "无法解析的地址") {
		t.Fatalf("非法 IP 应带可读说明，实际：%q", entries[3].Comment)
	}
	if entries[3].Line != 6 {
		t.Fatalf("非法行行号=%d，期望 6", entries[3].Line)
	}
	// 受控块标记
	if !entries[4].Managed {
		t.Fatalf("受控块条目应标 Managed：%+v", entries[4])
	}
}

// TestParseHostsManagedFlagBalanced 校验标记不成对时不误标后续全部条目。
func TestParseHostsManagedFlagBalanced(t *testing.T) {
	content := "1.1.1.1 a\n# >>> kore-sysconfig >>>\n2.2.2.2 b\n# <<< kore-sysconfig <<<\n3.3.3.3 c\n"
	entries, managed := parseHosts(content)
	if len(entries) != 3 || managed != 1 {
		t.Fatalf("entries=%d managed=%d", len(entries), managed)
	}
	if entries[2].Managed {
		t.Fatal("块结束后的条目不应标 Managed")
	}
}

// TestValidateTimezone 校验 IANA 白名单。
func TestValidateTimezone(t *testing.T) {
	for _, zone := range []string{"UTC", "Asia/Shanghai", "Europe/Berlin", "America/New_York"} {
		if reason := validateTimezone(zone); reason != "" {
			t.Fatalf("%q 应合法：%s", zone, reason)
		}
	}
	for _, zone := range []string{"", "Mars/Olympus", "../../etc/passwd", "asia/shanghai"} {
		if validateTimezone(zone) == "" {
			t.Fatalf("%q 应被拒绝", zone)
		}
	}
}

// TestResolveTimezoneFromSymlink 校验软链推断。
func TestResolveTimezoneFromSymlink(t *testing.T) {
	root := writeTree(t, map[string]string{
		"etc/localtime": "LINK:/usr/share/zoneinfo/Asia/Shanghai",
	})
	if got := resolveTimezone(root); got != "Asia/Shanghai" {
		t.Fatalf("时区推断=%q，期望 Asia/Shanghai", got)
	}
	// zoneinfo 元数据文件不应被当时区。
	root2 := writeTree(t, map[string]string{
		"etc/localtime": "LINK:/usr/share/zoneinfo/zone.tab",
		"etc/timezone":  "Europe/Paris\n",
	})
	if got := resolveTimezone(root2); got != "Europe/Paris" {
		t.Fatalf("zone.tab 应被跳过并回退 /etc/timezone，实际 %q", got)
	}
}

// TestTimezoneFromZoneinfoPath 覆盖各种路径形态。
func TestTimezoneFromZoneinfoPath(t *testing.T) {
	cases := map[string]string{
		"/usr/share/zoneinfo/Asia/Tokyo": "Asia/Tokyo",
		"/usr/share/zoneinfo/UTC":        "UTC",
		"/usr/share/zoneinfo/posix/UTC":  "",
		"/etc/localtime":                 "",
		"/usr/share/zoneinfo/zone.tab":   "",
		"/usr/share/zoneinfo/":           "",
	}
	for path, want := range cases {
		if got := timezoneFromZoneinfoPath(path); got != want {
			t.Fatalf("timezoneFromZoneinfoPath(%q)=%q，期望 %q", path, got, want)
		}
	}
}

// TestFormatUTCOffset 覆盖正负偏移与补零。
func TestFormatUTCOffset(t *testing.T) {
	cases := map[int]string{28800: "+08:00", 0: "+00:00", -18000: "-05:00", 19800: "+05:30", -34200: "-09:30"}
	for seconds, want := range cases {
		if got := formatUTCOffset(seconds); got != want {
			t.Fatalf("formatUTCOffset(%d)=%q，期望 %q", seconds, got, want)
		}
	}
}

// TestValidateSysctlValue 校验白名单与区间。
func TestValidateSysctlValue(t *testing.T) {
	valid := map[string]string{
		"net.core.somaxconn":           "4096",
		"vm.swappiness":                "10",
		"net.ipv4.ip_local_port_range": "10240 65000",
		"fs.file-max":                  "2097152",
		"net.ipv4.tcp_tw_reuse":        "1",
	}
	for key, value := range valid {
		if reason := validateSysctlValue(key, value); reason != "" {
			t.Fatalf("%s=%s 应合法：%s", key, value, reason)
		}
	}
	invalid := []struct{ key, value, fragment string }{
		{"kernel.core_pattern", "/tmp/evil", "不在可写白名单"},
		{"kernel.kptr_restrict", "0", "不在可写白名单"},
		{"vm.overcommit_memory", "1", "不在可写白名单"},
		{"net.ipv4.ip_forward", "1", "不在可写白名单"},
		{"net.core.somaxconn", "99999999", "128–65535"},
		{"vm.swappiness", "abc", "0–100"},
		{"vm.swappiness", "101", "0–100"},
		{"fs.file-max", "1", "1024–2097152"},
		{"net.ipv4.ip_local_port_range", "65000 10240", "起始端口必须小于"},
		{"net.ipv4.ip_local_port_range", "10240", "需要两个端口号"},
		{"net.core.somaxconn", "", "不能为空"},
	}
	for _, tc := range invalid {
		reason := validateSysctlValue(tc.key, tc.value)
		if reason == "" {
			t.Fatalf("%s=%s 应被拒绝", tc.key, tc.value)
		}
		if !strings.Contains(reason, tc.fragment) {
			t.Fatalf("%s=%s 的原因 %q 未包含 %q", tc.key, tc.value, reason, tc.fragment)
		}
	}
}

// TestAllowlistRejectsKernelFamily 是白名单的红线断言：kernel.* 整族一律不在表内。
func TestAllowlistRejectsKernelFamily(t *testing.T) {
	for _, key := range AllowlistKeys() {
		if strings.HasPrefix(key, "kernel.") {
			t.Fatalf("白名单不得包含 kernel.* 参数：%s", key)
		}
		if strings.Contains(key, "core_pattern") || strings.Contains(key, "modprobe") {
			t.Fatalf("白名单不得包含可提权参数：%s", key)
		}
	}
}

// TestSysctlPathEscapes 校验点分键转路径的注入防护。
func TestSysctlPathEscapes(t *testing.T) {
	path, ok := sysctlPath("/", "net.core.somaxconn")
	if !ok || path != "/proc/sys/net/core/somaxconn" {
		t.Fatalf("path=%q ok=%v", path, ok)
	}
	for _, bad := range []string{"", "net..core", "net/core", "net core", "$(id)", "net;rm"} {
		if _, ok := sysctlPath("/", bad); ok {
			t.Fatalf("%q 应被拒绝", bad)
		}
	}
}

// TestValidateSwapSize 校验换页文件大小边界。
func TestValidateSwapSize(t *testing.T) {
	if reason := validateSwapSize(2048); reason != "" {
		t.Fatalf("2048MB 应合法：%s", reason)
	}
	for _, size := range []int64{0, -1, 63, 2049} {
		if validateSwapSize(size) == "" {
			t.Fatalf("%d 应被拒绝", size)
		}
	}
}

// TestValidateSwapPath 是零侵入红线：swap 文件只能落在插件数据根内。
func TestValidateSwapPath(t *testing.T) {
	root := "/var/lib/kore/data/swap"
	if reason := validateSwapPath("swapfile", root); reason != "" {
		t.Fatalf("数据根内相对路径应合法：%s", reason)
	}
	if reason := validateSwapPath("/var/lib/kore/data/swap/swapfile", root); reason != "" {
		t.Fatalf("数据根内绝对路径应合法：%s", reason)
	}
	for _, path := range []string{
		"/etc/swapfile", "/tmp/swapfile", "/var/lib/kore/data/swap/../evil",
		"/var/lib/kore/data/swapfile",
	} {
		if validateSwapPath(path, root) == "" {
			t.Fatalf("%q 应被拒绝（越出数据根或含 ..）", path)
		}
	}
	if validateSwapPath("", root) == "" {
		t.Fatal("空路径应被拒绝")
	}
}

// TestValidateDevicePath 校验块设备路径形状。
func TestValidateDevicePath(t *testing.T) {
	for _, device := range []string{"/dev/sdb1", "/dev/nvme0n1p1", "/dev/mapper/vg-lv"} {
		if reason := validateDevicePath(device); reason != "" {
			t.Fatalf("%q 应合法：%s", device, reason)
		}
	}
	for _, device := range []string{"", "sdb1", "/dev/", "/dev/sdb/1", "/dev/../etc/passwd", "/dev/mapper/a/b"} {
		if validateDevicePath(device) == "" {
			t.Fatalf("%q 应被拒绝", device)
		}
	}
}

// TestValidateMountPoint 校验挂载点。
func TestValidateMountPoint(t *testing.T) {
	for _, point := range []string{"/mnt/data", "/srv/disk1", "/data"} {
		if reason := validateMountPoint(point); reason != "" {
			t.Fatalf("%q 应合法：%s", point, reason)
		}
	}
	for _, point := range []string{"", "mnt/data", "/", "/mnt/../etc", "/mnt\ndata"} {
		if validateMountPoint(point) == "" {
			t.Fatalf("%q 应被拒绝", point)
		}
	}
}

// TestValidateNotCriticalMount 是「不许把系统卸掉」的红线断言。
func TestValidateNotCriticalMount(t *testing.T) {
	for _, point := range []string{"/", "/usr", "/var", "/etc", "/boot", "/home", "/tmp"} {
		if validateNotCriticalMount(point) == "" {
			t.Fatalf("%q 是关键挂载点，必须拒绝卸载", point)
		}
	}
	// 关键点的**上级**同样致命（卸 /usr 的父级等于卸掉 /usr）。
	for _, point := range []string{"/usr", "/var"} {
		if validateNotCriticalMount(point) == "" {
			t.Fatalf("%q 是关键挂载点或其上级，必须拒绝卸载", point)
		}
	}
	// 反之，关键点的**下级**是独立挂载点，卸载不影响系统（如 /usr/local 单独挂盘）。
	for _, point := range []string{"/usr/local", "/var/lib"} {
		if reason := validateNotCriticalMount(point); reason != "" {
			t.Fatalf("%q 是独立下级挂载点，应允许卸载：%s", point, reason)
		}
	}
	if reason := validateNotCriticalMount("/mnt/data"); reason != "" {
		t.Fatalf("/mnt/data 应可卸载：%s", reason)
	}
	if reason := validateNotCriticalMount("/data"); reason != "" {
		t.Fatalf("/data 应可卸载：%s", reason)
	}
}

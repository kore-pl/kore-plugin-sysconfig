package sysconfig

import (
	"encoding/json"
	"testing"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// callJSON 调用方法并把结果解到 target；返回协议错误。
func callJSON(rt *Runtime, method string, params string, target any) *pluginapi.Error {
	var raw json.RawMessage
	if params != "" {
		raw = json.RawMessage(params)
	}
	result, perr := rt.Call(method, raw)
	if perr != nil {
		return perr
	}
	if target != nil {
		if err := json.Unmarshal(result, target); err != nil {
			return internalErr("测试解码失败: " + err.Error())
		}
	}
	return nil
}

// TestCallOverview 校验概览的全字段落位（用夹具 /proc）。
func TestCallOverview(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var overview Overview
	if perr := callJSON(rt, "sysconfig.overview", "", &overview); perr != nil {
		t.Fatalf("overview 失败: %v", perr)
	}
	if overview.Host.Hostname != "kore-test" {
		t.Fatalf("Hostname=%q", overview.Host.Hostname)
	}
	if overview.Host.OSName != "Ubuntu 24.04.1 LTS" {
		t.Fatalf("OSName=%q", overview.Host.OSName)
	}
	if overview.Host.Kernel != "6.8.0-45-generic" {
		t.Fatalf("Kernel=%q", overview.Host.Kernel)
	}
	if overview.Host.UptimeS != 12345 {
		t.Fatalf("UptimeS=%d", overview.Host.UptimeS)
	}
	if overview.CPU.Model == "" || overview.CPU.Cores == 0 {
		t.Fatalf("CPU 段为空：%+v", overview.CPU)
	}
	if overview.Memory.TotalBytes != 16384000*1024 {
		t.Fatalf("Memory.TotalBytes=%d", overview.Memory.TotalBytes)
	}
	if overview.Memory.SwapTotalBytes != 2097148*1024 {
		t.Fatalf("SwapTotalBytes=%d", overview.Memory.SwapTotalBytes)
	}
	if len(overview.Disks) == 0 {
		t.Fatal("Disks 不应为空")
	}
	if overview.Load.Load1 != 0.52 {
		t.Fatalf("Load1=%v", overview.Load.Load1)
	}
	if overview.CollectedAt == "" {
		t.Fatal("CollectedAt 不应为空")
	}
}

// TestOverviewDiskExcludesPseudoFS 校验 /proc 与 /sys 不做容量统计（StatsAvailable=false）。
func TestOverviewDiskExcludesPseudoFS(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var overview Overview
	if perr := callJSON(rt, "sysconfig.overview", "", &overview); perr != nil {
		t.Fatalf("%v", perr)
	}
	for _, disk := range overview.Disks {
		if disk.FSType == "proc" || disk.FSType == "sysfs" {
			if disk.StatsAvailable {
				t.Fatalf("假文件系统 %s 不应有容量统计：%+v", disk.FSType, disk)
			}
			if disk.TotalBytes != 0 {
				t.Fatalf("假文件系统不应给出 TotalBytes：%+v", disk)
			}
		}
	}
	// 真实挂载点（/）必须标记只读状态与选项。
	foundRoot := false
	for _, disk := range overview.Disks {
		if disk.MountPoint == "/" {
			foundRoot = true
			if disk.ReadOnly {
				t.Fatal("/ 在夹具里是 rw")
			}
			if len(disk.MountOptions) == 0 {
				t.Fatal("挂载选项不应为空")
			}
		}
	}
	if !foundRoot {
		t.Fatal("夹具应包含 / 挂载点")
	}
}

// TestCallHostnameGet 校验主机名读取与写能力标注。
func TestCallHostnameGet(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var result HostnameResult
	if perr := callJSON(rt, "sysconfig.hostname.get", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if result.Hostname != "kore-test" {
		t.Fatalf("Hostname=%q", result.Hostname)
	}
	if result.Writable {
		t.Fatal("当前不应可写")
	}
	if result.BlockedReason == "" {
		t.Fatal("不可写时必须给原因")
	}
	// 带点的主机名要给 FQDN。
	rt2 := newTestRuntime(t, map[string]string{
		"proc/sys/kernel/hostname": "app.example.com\n",
	})
	var fqdn HostnameResult
	if perr := callJSON(rt2, "sysconfig.hostname.get", "", &fqdn); perr != nil {
		t.Fatalf("%v", perr)
	}
	if fqdn.FQDN != "app.example.com" {
		t.Fatalf("FQDN=%q", fqdn.FQDN)
	}
}

// TestCallTimezoneGet 校验时区与 NTP 三态。
func TestCallTimezoneGet(t *testing.T) {
	rt := newTestRuntime(t, map[string]string{
		"etc/localtime": "LINK:/usr/share/zoneinfo/Asia/Shanghai",
	})
	var result TimezoneResult
	if perr := callJSON(rt, "sysconfig.timezone.get", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if result.Timezone != "Asia/Shanghai" {
		t.Fatalf("Timezone=%q", result.Timezone)
	}
	if result.UTCOffset == "" {
		t.Fatal("UTCOffset 不应为空")
	}
	// 夹具没有 /run/systemd/timesync/synchronized，也没配置文件 → unknown + 无服务。
	if result.NTPSynchronized != "unknown" {
		t.Fatalf("无信号时 NTP 状态应为 unknown，实际 %q", result.NTPSynchronized)
	}
	if len(result.Timezones) == 0 {
		t.Fatal("时区白名单不应为空")
	}
	if result.Writable {
		t.Fatal("当前不应可写")
	}
}

// TestNTPStates 校验三态判定（已同步 / 未知）。
func TestNTPStates(t *testing.T) {
	synced := writeTree(t, map[string]string{
		"run/systemd/timesync/synchronized": "",
	})
	if got := ntpSyncState(synced); got != "true" {
		t.Fatalf("已同步应返回 true，实际 %q", got)
	}
	if got := ntpSyncState(synced + "missing/"); got != "unknown" {
		t.Fatalf("无信号应返回 unknown，实际 %q", got)
	}
}

// TestDetectNTPService 校验服务探测。
func TestDetectNTPService(t *testing.T) {
	cases := map[string]string{
		"etc/systemd/timesyncd.conf": "systemd-timesyncd",
		"etc/chrony/chrony.conf":     "chronyd",
		"etc/ntp.conf":               "ntpd",
	}
	for path, want := range cases {
		root := writeTree(t, map[string]string{path: ""})
		if got := detectNTPService(root); got != want {
			t.Fatalf("%s → %q，期望 %q", path, got, want)
		}
	}
	empty := writeTree(t, map[string]string{"etc/hostname": ""})
	if got := detectNTPService(empty); got != "" {
		t.Fatalf("无 NTP 配置应返回空串，实际 %q", got)
	}
}

// TestCallSwapGet 校验 swap 清单与 swappiness。
func TestCallSwapGet(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var result SwapResult
	if perr := callJSON(rt, "sysconfig.swap.get", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if len(result.Entries) != 1 || result.Entries[0].Path != "/swapfile" {
		t.Fatalf("Entries=%+v", result.Entries)
	}
	if result.Swappiness != 60 {
		t.Fatalf("Swappiness=%d", result.Swappiness)
	}
	if result.MaxFileBytes != swapFileLimit {
		t.Fatalf("MaxFileBytes=%d", result.MaxFileBytes)
	}
	if result.DataRoot == "" {
		t.Fatal("DataRoot 不应为空")
	}
	if result.Writable {
		t.Fatal("当前不应可写")
	}
}

// TestCallHostsGet 校验 hosts 读取。
func TestCallHostsGet(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var result HostsResult
	if perr := callJSON(rt, "sysconfig.hosts.get", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if result.Path != "/etc/hosts" {
		t.Fatalf("Path=%q", result.Path)
	}
	if result.Total != len(result.Entries) {
		t.Fatalf("Total=%d 与条目数 %d 不一致", result.Total, len(result.Entries))
	}
	if result.ManagedCount != 1 {
		t.Fatalf("ManagedCount=%d", result.ManagedCount)
	}
	if result.Raw == "" {
		t.Fatal("Raw 不应为空")
	}
	if result.Truncated {
		t.Fatal("夹具内容不应被截断")
	}
	if result.Writable {
		t.Fatal("当前不应可写")
	}
}

// TestCallHostsGetMissingFile 校验 hosts 不存在时的降级（空列表而非报错）。
func TestCallHostsGetMissingFile(t *testing.T) {
	rt := newTestRuntime(t, map[string]string{"etc/hosts.other": ""})
	// 删掉 etc/hosts：写成空内容等价于"文件存在但为空"，这里直接建新树验证缺失分支。
	root := writeTree(t, map[string]string{"etc/os-release": ""})
	// 夹具以非 root 运行且不注入通道：写能力可用性按「fail-closed」展示。
	no := false
	rt = NewRuntime(Options{Root: root, StateDir: root + "data", RootUser: &no})
	var result HostsResult
	if perr := callJSON(rt, "sysconfig.hosts.get", "", &result); perr != nil {
		t.Fatalf("文件缺失不应报错: %v", perr)
	}
	if result.Total != 0 || len(result.Entries) != 0 {
		t.Fatalf("文件缺失应为空列表：%+v", result)
	}
}

// TestCallSysctlGet 校验参数读取与白名单标注。
func TestCallSysctlGet(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var result SysctlResult
	if perr := callJSON(rt, "sysconfig.sysctl.get", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if len(result.Allowlist) == 0 {
		t.Fatal("Allowlist 不应为空")
	}
	if result.PersistDir != "/etc/sysctl.d/" {
		t.Fatalf("PersistDir=%q", result.PersistDir)
	}
	byKey := make(map[string]SysctlParam, len(result.Params))
	for _, param := range result.Params {
		byKey[param.Key] = param
	}
	// 白名单内且能读到的参数：值 + 可写 + 持久化路径。
	somaxconn, ok := byKey["net.core.somaxconn"]
	if !ok {
		t.Fatal("缺少 net.core.somaxconn")
	}
	if somaxconn.Value != "4096" {
		t.Fatalf("somaxconn 值=%q", somaxconn.Value)
	}
	if !somaxconn.Writable {
		t.Fatal("net.core.somaxconn 应在白名单内")
	}
	if somaxconn.PersistPath == "" {
		t.Fatal("白名单参数应有持久化路径")
	}
	// 观测项：可读但不可写。
	forward, ok := byKey["net.ipv4.ip_forward"]
	if !ok {
		t.Fatal("缺少观测项 net.ipv4.ip_forward")
	}
	if forward.Value != "0" {
		t.Fatalf("ip_forward 值=%q", forward.Value)
	}
	if forward.Writable {
		t.Fatal("ip_forward 不得可写")
	}
	if result.Writable {
		t.Fatal("当前不应可写")
	}
}

// TestCallDiskList 校验挂载与未挂载候选。
func TestCallDiskList(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var result DiskListResult
	if perr := callJSON(rt, "sysconfig.disk.list", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if len(result.Mounts) == 0 {
		t.Fatal("Mounts 不应为空")
	}
	if result.FstabPath != "/etc/fstab" {
		t.Fatalf("FstabPath=%q", result.FstabPath)
	}
	// 候选只收**未挂载的分区**：
	//   sda1 已挂载 → 不进；sdb1 已挂载 → 不进；
	//   sdc / nvme0n1 是整盘 → 不进（整盘上通常有分区表，直接挂会误挂）；
	//   nvme0n1p1 未挂载的分区 → 进。
	devices := make(map[string]bool, len(result.Candidates))
	for _, candidate := range result.Candidates {
		devices[candidate.Device] = true
	}
	if !devices["/dev/nvme0n1p1"] {
		t.Fatalf("未挂载分区 /dev/nvme0n1p1 应在候选内：%v", result.Candidates)
	}
	if devices["/dev/sda1"] {
		t.Fatal("已挂载的 /dev/sda1 不应在候选内")
	}
	if devices["/dev/sdb1"] {
		t.Fatal("已挂载的 /dev/sdb1 不应在候选内")
	}
	if devices["/dev/nvme0n1"] {
		t.Fatal("整盘 nvme0n1 不应在候选内（只收分区）")
	}
	if devices["/dev/sdc"] {
		t.Fatal("整盘 sdc 不应在候选内（只收分区）")
	}
	if result.Writable {
		t.Fatal("当前不应可写")
	}
}

// TestCallCapabilities 校验能力矩阵输出。
func TestCallCapabilities(t *testing.T) {
	rt := newTestRuntime(t, nil)
	var result Capabilities
	if perr := callJSON(rt, "sysconfig.capabilities", "", &result); perr != nil {
		t.Fatalf("%v", perr)
	}
	if result.PluginID != "sysconfig" || result.Version != "0.1.0" {
		t.Fatalf("标识错误：%+v", result)
	}
	if len(result.Methods) == 0 || len(result.Blockers) == 0 {
		t.Fatalf("能力矩阵不完整：%+v", result)
	}
}

// TestUnknownMethodNotFound 校验未知方法回 E_NOTFOUND。
func TestUnknownMethodNotFound(t *testing.T) {
	rt := newTestRuntime(t, nil)
	_, perr := rt.Call("sysconfig.nope", nil)
	if perr == nil || perr.Code != pluginapi.E_NOTFOUND {
		t.Fatalf("期望 E_NOTFOUND，实际 %+v", perr)
	}
}

// TestNonLinuxUnsupported 校验非 Linux 平台显式降级（不静默返回空）。
func TestNonLinuxUnsupported(t *testing.T) {
	rt := NewRuntime(Options{Root: t.TempDir() + "/", GOOS: "darwin"})
	_, perr := rt.Call("sysconfig.overview", nil)
	if perr == nil || perr.Code != pluginapi.E_UNSUPPORTED {
		t.Fatalf("期望 E_UNSUPPORTED，实际 %+v", perr)
	}
}

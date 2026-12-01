package sysconfig

import (
	"testing"
)

// TestParseUptime 覆盖正常值与畸形输入。
func TestParseUptime(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int64
	}{
		{"正常", "12345.67 98765.43\n", 12345},
		{"空串", "", 0},
		{"只有空白", "   \n", 0},
		{"非数字", "abc def", 0},
		{"负数", "-100 200", 0},
		{"整秒", "100 200", 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseUptimeSeconds(tc.in); got != tc.want {
				t.Fatalf("parseUptimeSeconds(%q)=%d，期望 %d", tc.in, got, tc.want)
			}
		})
	}
}

// TestParseOSRelease 校验三字段提取与引号剥除。
func TestParseOSRelease(t *testing.T) {
	content := "PRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\nNAME=\"Debian\"\nID=debian\nVERSION_ID=\"12\"\n"
	name, id, version := parseOSRelease(content)
	if name != "Debian GNU/Linux 12 (bookworm)" {
		t.Fatalf("name=%q", name)
	}
	if id != "debian" {
		t.Fatalf("id=%q", id)
	}
	if version != "12" {
		t.Fatalf("version=%q", version)
	}
	// PRETTY_NAME 缺失时回退 NAME。
	name2, _, _ := parseOSRelease("NAME=Alpine\nID=alpine\n")
	if name2 != "Alpine" {
		t.Fatalf("回退 NAME 失败：%q", name2)
	}
	// 空内容是合法输入，不 panic。
	if name3, _, _ := parseOSRelease(""); name3 != "" {
		t.Fatalf("空内容应为空串，实际 %q", name3)
	}
}

// TestParseCPUInfo 校验物理核去重与型号提取。
func TestParseCPUInfo(t *testing.T) {
	content := "processor\t: 0\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t\t: 0\ncpu MHz\t\t: 2000.000\n\n" +
		"processor\t: 1\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t\t: 1\ncpu MHz\t\t: 2100.000\n\n" +
		"processor\t: 2\nmodel name\t: Test CPU\nphysical id\t: 0\ncore id\t\t: 0\ncpu MHz\t\t: 2000.000\n\n" +
		"processor\t: 3\nmodel name\t: Test CPU\nphysical id\t: 1\ncore id\t\t: 0\ncpu MHz\t\t: 2000.000\n\n"

	info := parseCPUInfo(content, 4)
	if info.Model != "Test CPU" {
		t.Fatalf("Model=%q", info.Model)
	}
	if info.Cores != 4 {
		t.Fatalf("Cores=%d", info.Cores)
	}
	// (0,0) (0,1) (1,0) 三个唯一组合 → 3 物理核（第 4 个是 (0,0) 重复）。
	if info.PhysicalCores != 3 {
		t.Fatalf("PhysicalCores=%d，期望 3", info.PhysicalCores)
	}
	if info.MHz != 2000 {
		t.Fatalf("MHz=%v，期望 2000", info.MHz)
	}
}

// TestParseCPUInfoWithoutTopology 校验无 physical/core id 时的诚实降级。
func TestParseCPUInfoWithoutTopology(t *testing.T) {
	content := "processor\t: 0\nmodel name\t: ARMv8 Processor\n\nprocessor\t: 1\nmodel name\t: ARMv8 Processor\n\n"
	info := parseCPUInfo(content, 2)
	if info.PhysicalCores != 2 {
		t.Fatalf("无拓扑信息时应退回逻辑核数 2，实际 %d", info.PhysicalCores)
	}
	if info.Cores != 2 {
		t.Fatalf("Cores=%d", info.Cores)
	}
}

// TestParseLoadAvg 覆盖负载与进程数解析。
func TestParseLoadAvg(t *testing.T) {
	info := parseLoadAvg("0.52 0.58 0.59 1/1234 56789\n", 4)
	if info.Load1 != 0.52 || info.Load5 != 0.58 || info.Load15 != 0.59 {
		t.Fatalf("负载解析错误：%+v", info)
	}
	if info.RunningProcs != 1 || info.TotalProcs != 1234 {
		t.Fatalf("进程数解析错误：%+v", info)
	}
	// 0.52/4*100 = 13.0
	if info.LoadPercent != 13 {
		t.Fatalf("LoadPercent=%v，期望 13", info.LoadPercent)
	}
	// 核数为 0 时不做百分比（避免除零）。
	zero := parseLoadAvg("1.0 1.0 1.0 1/1 1", 0)
	if zero.LoadPercent != 0 {
		t.Fatalf("核数 0 时不应计算百分比，实际 %v", zero.LoadPercent)
	}
}

// TestParseMemInfo 校验 kB 换算与缺字段容忍。
func TestParseMemInfo(t *testing.T) {
	mem := parseMemInfo("MemTotal:       16384000 kB\nMemAvailable:    8192000 kB\nHugePages_Total:       0\n")
	if mem["MemTotal"] != 16384000*1024 {
		t.Fatalf("MemTotal=%d", mem["MemTotal"])
	}
	if mem["HugePages_Total"] != 0 {
		t.Fatalf("无单位字段应保持原值，实际 %d", mem["HugePages_Total"])
	}
	// 畸形行被跳过，不 panic。
	_ = parseMemInfo("garbage line without colon\n:   \nMemTotal: abc kB\n")
}

// TestMemoryInfo 校验可用内存回退与百分比。
func TestMemoryInfo(t *testing.T) {
	mem := map[string]uint64{
		"MemTotal": 8 << 30, "MemAvailable": 2 << 30,
	}
	info := memoryInfo(mem, 1<<30, 512<<20)
	if info.UsedBytes != 6<<30 {
		t.Fatalf("UsedBytes=%d", info.UsedBytes)
	}
	if info.UsedPercent != 75 {
		t.Fatalf("UsedPercent=%v，期望 75", info.UsedPercent)
	}
	if info.SwapUsedPercent != 50 {
		t.Fatalf("SwapUsedPercent=%v，期望 50", info.SwapUsedPercent)
	}

	// MemAvailable 缺失时退回 Free+Buffers+Cached。
	legacy := map[string]uint64{
		"MemTotal": 4 << 30, "MemFree": 1 << 30, "Buffers": 1 << 29, "Cached": 1 << 29,
	}
	legacyInfo := memoryInfo(legacy, 0, 0)
	if legacyInfo.AvailableBytes != 2<<30 {
		t.Fatalf("回退可用内存=%d", legacyInfo.AvailableBytes)
	}
	// Swap 为 0 时百分比为 0，不产生 NaN。
	if legacyInfo.SwapUsedPercent != 0 {
		t.Fatalf("无 swap 时应为 0，实际 %v", legacyInfo.SwapUsedPercent)
	}
}

// TestParseSwaps 校验表头跳过与条目解析。
func TestParseSwaps(t *testing.T) {
	content := "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n" +
		"/swapfile                               file\t\t2097148\t\t1048572\t\t-2\n" +
		"/dev/sda2                               partition\t8388604\t\t0\t\t-3\n"
	entries := parseSwaps(content)
	if len(entries) != 2 {
		t.Fatalf("条目数=%d", len(entries))
	}
	if entries[0].path != "/swapfile" || entries[0].kind != "file" {
		t.Fatalf("首条=%+v", entries[0])
	}
	if entries[0].priority != -2 {
		t.Fatalf("优先级=%d", entries[0].priority)
	}
	// 只有表头 → 空列表。
	if len(parseSwaps("Filename Type Size Used Priority\n")) != 0 {
		t.Fatal("表头应被跳过")
	}
}

// TestSwapResult 校验汇总与 KiB→字节换算。
func TestSwapResult(t *testing.T) {
	result := swapResult([]swapEntryRaw{
		{path: "/swapfile", kind: "file", sizeKiB: 1024, usedKiB: 512, priority: -2},
	}, 60, "/data/swap", swapFileLimit)
	if result.TotalBytes != 1024*1024 {
		t.Fatalf("TotalBytes=%d", result.TotalBytes)
	}
	if result.UsedBytes != 512*1024 {
		t.Fatalf("UsedBytes=%d", result.UsedBytes)
	}
	if result.Swappiness != 60 {
		t.Fatalf("Swappiness=%d", result.Swappiness)
	}
}

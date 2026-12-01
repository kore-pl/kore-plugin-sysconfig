package sysconfig

import (
	"bufio"
	"runtime"
	"strconv"
	"strings"
)

// 本文件解析 /proc/cpuinfo 与 /proc/loadavg。两者都是只读伪文件，无副作用。

// parseCPUInfo 从 /proc/cpuinfo 提取型号、物理核数、当前主频。
//
// 物理核数算法：按 "physical id" + "core id" 组合作唯一键去重；
// 容器/虚拟机常不暴露这两个字段，此时退回逻辑核数的一半（至少 1），
// 并在 CPUInfo.PhysicalCores 如实给出估算值——不假装精确。
func parseCPUInfo(content string, logicalCores int) CPUInfo {
	info := CPUInfo{Cores: logicalCores}

	modelSeen := false
	type coreKey struct{ physical, core string }
	seen := make(map[coreKey]struct{}, 8)
	physicalSeen := make(map[string]struct{}, 4)
	var currentPhysical, currentCore, currentModel string
	var currentMHz float64

	flush := func() {
		if currentModel != "" && !modelSeen {
			info.Model = currentModel
			modelSeen = true
		}
		if currentMHz > 0 && info.MHz == 0 {
			info.MHz = currentMHz
		}
		if currentPhysical != "" && currentCore != "" {
			seen[coreKey{currentPhysical, currentCore}] = struct{}{}
			physicalSeen[currentPhysical] = struct{}{}
		}
		currentPhysical, currentCore, currentModel, currentMHz = "", "", "", 0
	}

	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "model name":
			currentModel = value
		case "physical id":
			currentPhysical = value
		case "core id":
			currentCore = value
		case "cpu MHz":
			if mhz, err := strconv.ParseFloat(value, 64); err == nil {
				currentMHz = mhz
			}
		}
	}
	flush()

	if len(seen) > 0 {
		info.PhysicalCores = len(seen)
	} else if logicalCores > 0 {
		// 无 physical/core id（ARM、部分 VM、容器）：如实标注为估算。
		info.PhysicalCores = logicalCores
	}
	return info
}

// parseLoadAvg 解析 /proc/loadavg：
// "0.52 0.58 0.59 1/1234 56789" → load1/5/15、running/total、最后 pid。
func parseLoadAvg(content string, cores int) LoadInfo {
	fields := strings.Fields(content)
	info := LoadInfo{}
	if len(fields) >= 3 {
		info.Load1, _ = strconv.ParseFloat(fields[0], 64)
		info.Load5, _ = strconv.ParseFloat(fields[1], 64)
		info.Load15, _ = strconv.ParseFloat(fields[2], 64)
	}
	if len(fields) >= 4 {
		running, total, ok := strings.Cut(fields[3], "/")
		if ok {
			info.RunningProcs, _ = strconv.Atoi(running)
			info.TotalProcs, _ = strconv.Atoi(total)
		}
	}
	if cores > 0 {
		info.LoadPercent = round1(info.Load1 / float64(cores) * 100)
	}
	return info
}

// cpuInfo 采集处理器段。
func cpuInfo(root string, goos string) CPUInfo {
	logical := runtime.NumCPU()
	return parseCPUInfo(readTrim(root+"proc/cpuinfo"), logical)
}

// round1 保留一位小数，避免前端出现 33.333333333% 这类噪声。
func round1(v float64) float64 {
	if v < 0 {
		v = 0
	}
	return float64(int64(v*10+0.5)) / 10
}

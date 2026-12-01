package sysconfig

// 本文件是 sysconfig 插件对外 schema 的**唯一定义处**。
//
// 硬约束（AGENTS.md 第 6 条 / G-24）：对外结构体禁 any / object / map[string]any。
// 每个字段都显式定形，前端因此可以在不读 Go 源码的情况下按字段名渲染。

// Overview 是 sysinfo.overview 的结果：主机身份 + 资源总览。
type Overview struct {
	// Host 是主机身份段（主机名 / OS / 内核 / 架构 / 运行时长）。
	Host HostInfo `json:"host"`
	// CPU 是处理器信息段。
	CPU CPUInfo `json:"cpu"`
	// Memory 是内存与 Swap 段。
	Memory MemoryInfo `json:"memory"`
	// Disks 是各分区用量段。
	Disks []DiskUsage `json:"disks"`
	// Load 是负载段。
	Load LoadInfo `json:"load"`
	// CollectedAt 是本次采集时刻（RFC3339），前端据此显示「数据新鲜度」。
	CollectedAt string `json:"collected_at"`
}

// HostInfo 是主机身份信息。
type HostInfo struct {
	// Hostname 是当前静态主机名（读 /proc/sys/kernel/hostname）。
	Hostname string `json:"hostname"`
	// OSName 是发行版可读名（如 "Ubuntu 24.04.1 LTS"）；读不到时为空串。
	OSName string `json:"os_name"`
	// OSID 是发行版标识（如 "ubuntu"）；读不到时为空串。
	OSID string `json:"os_id"`
	// OSVersion 是发行版版本号（如 "24.04"）。
	OSVersion string `json:"os_version"`
	// Kernel 是内核版本（读 /proc/sys/kernel/osrelease）。
	Kernel string `json:"kernel"`
	// Arch 是机器架构（如 "x86_64"）。
	Arch string `json:"arch"`
	// UptimeS 是系统运行时长（秒）。
	UptimeS int64 `json:"uptime_s"`
	// BootTime 是由运行时长反推的开机时刻（RFC3339）；无法推算时为空串。
	BootTime string `json:"boot_time"`
}

// CPUInfo 是处理器信息。
type CPUInfo struct {
	// Model 是型号可读名（/proc/cpuinfo 的 model name）。
	Model string `json:"model"`
	// Cores 是逻辑核数（runtime.NumCPU 与 cpuinfo 取一致值）。
	Cores int `json:"cores"`
	// PhysicalCores 是物理核数（cpuinfo 去重 physical id + core id）；解析不到时为 0。
	PhysicalCores int `json:"physical_cores"`
	// MHz 是当前主频（MHz）；读不到时为 0。
	MHz float64 `json:"mhz"`
}

// MemoryInfo 是内存与 Swap 汇总。
type MemoryInfo struct {
	// TotalBytes 是物理内存总量。
	TotalBytes uint64 `json:"total_bytes"`
	// AvailableBytes 是可用内存（MemAvailable，比 MemFree 更能反映真实可用量）。
	AvailableBytes uint64 `json:"available_bytes"`
	// UsedBytes = Total - Available。
	UsedBytes uint64 `json:"used_bytes"`
	// UsedPercent 是已用百分比（保留一位小数）。
	UsedPercent float64 `json:"used_percent"`
	// SwapTotalBytes 是 Swap 总量。
	SwapTotalBytes uint64 `json:"swap_total_bytes"`
	// SwapUsedBytes 是 Swap 已用量。
	SwapUsedBytes uint64 `json:"swap_used_bytes"`
	// SwapUsedPercent 是 Swap 已用百分比；无 Swap 时为 0。
	SwapUsedPercent float64 `json:"swap_used_percent"`
}

// DiskUsage 是单个分区/挂载点的用量。
type DiskUsage struct {
	// Device 是设备名（/proc/mounts 第一列）。
	Device string `json:"device"`
	// MountPoint 是挂载点。
	MountPoint string `json:"mount_point"`
	// FSType 是文件系统类型。
	FSType string `json:"fstype"`
	// TotalBytes / UsedBytes / AvailableBytes 是 statfs 统计；不可读时为 0。
	TotalBytes     uint64 `json:"total_bytes"`
	UsedBytes      uint64 `json:"used_bytes"`
	AvailableBytes uint64 `json:"available_bytes"`
	// UsedPercent 是已用百分比。
	UsedPercent float64 `json:"used_percent"`
	// ReadOnly 表示是否只读挂载。
	ReadOnly bool `json:"read_only"`
	// MountOptions 是挂载选项原文（逗号分隔，已拆分）。
	MountOptions []string `json:"mount_options"`
	// StatsAvailable 为 false 时表示 statfs 失败（如权限/假文件系统），
	// 此时三个字节字段无意义，前端必须显示「不可读」而不是 0%。
	StatsAvailable bool `json:"stats_available"`
}

// LoadInfo 是系统负载。
type LoadInfo struct {
	// Load1 / Load5 / Load15 是 1/5/15 分钟平均负载。
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
	// RunningProcs / TotalProcs 是 /proc/loadavg 的运行中与总进程/线程数。
	RunningProcs int `json:"running_procs"`
	TotalProcs   int `json:"total_procs"`
	// LoadPercent = load1 / 逻辑核数 × 100，便于前端画同尺度仪表。
	LoadPercent float64 `json:"load_percent"`
}

// HostnameResult 是 hostname.get 的结果。
type HostnameResult struct {
	// Hostname 是当前主机名。
	Hostname string `json:"hostname"`
	// FQDN 是内核视角的完整域名（/proc/sys/kernel/hostname 无点则为空串）。
	FQDN string `json:"fqdn"`
	// Writable 表示本插件**当前是否具备**改写主机名的通道。
	Writable bool `json:"writable"`
	// BlockedReason 在 Writable=false 时说明为什么不能写（人话）。
	BlockedReason string `json:"blocked_reason,omitempty"`
}

// TimezoneResult 是 timezone.get 的结果。
type TimezoneResult struct {
	// Timezone 是当前时区（IANA 名，如 "Asia/Shanghai"）。
	Timezone string `json:"timezone"`
	// LocalTime 是按当前时区格式化的本地时间（RFC3339）。
	LocalTime string `json:"local_time"`
	// UTCOffset 是当前 UTC 偏移（如 "+08:00"）。
	UTCOffset string `json:"utc_offset"`
	// NTPSynchronized 是三态：true 已同步 / false 明确未同步 / "unknown" 无信号。
	NTPSynchronized string `json:"ntp_synchronized"`
	// NTPService 是探测到的 NTP 服务名（systemd-timesyncd / chronyd / ntpd / ""）。
	NTPService string `json:"ntp_service"`
	// Timezones 是白名单 IANA 时区列表（供前端下拉，避免用户手打错）。
	Timezones []string `json:"timezones"`
	// Writable / BlockedReason 同 HostnameResult。
	Writable      bool   `json:"writable"`
	BlockedReason string `json:"blocked_reason,omitempty"`
}

// SwapEntry 是一个 swap 设备/文件。
type SwapEntry struct {
	// Path 是设备或文件路径（/proc/swaps 第一列）。
	Path string `json:"path"`
	// Type 是 "partition" 或 "file"。
	Type string `json:"type"`
	// SizeBytes / UsedBytes 是大小与已用。
	SizeBytes uint64 `json:"size_bytes"`
	UsedBytes uint64 `json:"used_bytes"`
	// Priority 是 swap 优先级。
	Priority int `json:"priority"`
}

// SwapResult 是 swap.get 的结果。
type SwapResult struct {
	// Entries 是当前启用的 swap 清单。
	Entries []SwapEntry `json:"entries"`
	// TotalBytes / UsedBytes 是合计。
	TotalBytes uint64 `json:"total_bytes"`
	UsedBytes  uint64 `json:"used_bytes"`
	// Swappiness 是 vm.swappiness 当前值；读不到时为 -1。
	Swappiness int `json:"swappiness"`
	// MaxFileBytes 是本插件允许创建的 swap 文件上限（写能力就绪后的边界）。
	MaxFileBytes uint64 `json:"max_file_bytes"`
	// DataRoot 是 swap 文件的落盘根（安装数据根内，零侵入）。
	DataRoot string `json:"data_root"`
	// Writable / BlockedReason 同上。
	Writable      bool   `json:"writable"`
	BlockedReason string `json:"blocked_reason,omitempty"`
}

// HostsEntry 是 /etc/hosts 的一行条目。
type HostsEntry struct {
	// Line 是该条目在文件中的行号（1 起）。
	Line int `json:"line"`
	// IP 是地址（IPv4 或 IPv6）。
	IP string `json:"ip"`
	// Hostnames 是同一行绑定的主机名列表。
	Hostnames []string `json:"hostnames"`
	// Comment 是该行行尾注释（不含 #）。
	Comment string `json:"comment"`
	// Managed 表示该行落在 kore 受控块内（# >>> kore-sysconfig >>> … # <<<）。
	Managed bool `json:"managed"`
}

// HostsResult 是 hosts.get 的结果。
type HostsResult struct {
	// Entries 是解析后的条目（不含纯注释行与空行）。
	Entries []HostsEntry `json:"entries"`
	// Total 是条目数。
	Total int `json:"total"`
	// ManagedCount 是受控块内条目数。
	ManagedCount int `json:"managed_count"`
	// Raw 是文件原文（限长，供编辑器「源码视图」）。
	Raw string `json:"raw"`
	// Truncated 表示 Raw 因超长被截断。
	Truncated bool `json:"truncated"`
	// Path 是读取路径（固定 /etc/hosts）。
	Path string `json:"path"`
	// Writable / BlockedReason 同上。
	Writable      bool   `json:"writable"`
	BlockedReason string `json:"blocked_reason,omitempty"`
}

// SysctlParam 是一个内核参数。
type SysctlParam struct {
	// Key 是点分参数名（如 net.core.somaxconn）。
	Key string `json:"key"`
	// Value 是当前值（多值参数的多个分量以空格连接）。
	Value string `json:"value"`
	// Writable 表示该参数是否在**本插件白名单**内（可被 set 的唯一集合）。
	Writable bool `json:"writable"`
	// PersistPath 是持久化落点（写能力就绪后）：/etc/sysctl.d/kore-sysconfig-*.conf。
	PersistPath string `json:"persist_path,omitempty"`
	// Description 是中文一行说明（面向小白）。
	Description string `json:"description"`
}

// SysctlResult 是 sysctl.get 的结果。
type SysctlResult struct {
	// Params 是读到的参数清单。
	Params []SysctlParam `json:"params"`
	// Allowlist 是本插件允许写入的白名单键（拒绝 kernel.* 等危险族）。
	Allowlist []string `json:"allowlist"`
	// PersistDir 是持久化目录（/etc/sysctl.d/）。
	PersistDir string `json:"persist_dir"`
	// Writable / BlockedReason 同上。
	Writable      bool   `json:"writable"`
	BlockedReason string `json:"blocked_reason,omitempty"`
}

// DiskListResult 是 disk.list 的结果。
type DiskListResult struct {
	// Mounts 是当前挂载清单（含只读与选项）。
	Mounts []DiskUsage `json:"mounts"`
	// Candidates 是「已发现但未挂载」的块设备候选（/proc/partitions 中无挂载点者）。
	Candidates []DiskCandidate `json:"candidates"`
	// FstabPath 是 fstab 路径。
	FstabPath string `json:"fstab_path"`
	// Writable / BlockedReason 同上。
	Writable      bool   `json:"writable"`
	BlockedReason string `json:"blocked_reason,omitempty"`
}

// DiskCandidate 是一个未挂载的块设备。
type DiskCandidate struct {
	// Device 是设备路径（/dev/sdb1）。
	Device string `json:"device"`
	// SizeBytes 是设备大小；读不到时为 0。
	SizeBytes uint64 `json:"size_bytes"`
	// FSType 是探测到的文件系统类型；未探测时为空串。
	FSType string `json:"fstype"`
}

// Capabilities 是 sysconfig.capabilities 的结果：诚实声明哪些操作可用。
type Capabilities struct {
	// PluginID / Version 是自我标识。
	PluginID string `json:"plugin_id"`
	Version  string `json:"version"`
	// Root 表示插件进程是否以 root 运行（决定「本身能不能直接写」）。
	Root bool `json:"root"`
	// Methods 是每个方法的可用性声明（read 恒可用；write 依赖宿主提权通道）。
	Methods []MethodCapability `json:"methods"`
	// Blockers 是当前阻止写操作的**具体**缺口清单。
	Blockers []Blocker `json:"blockers"`
}

// MethodCapability 是单个方法的可用性。
type MethodCapability struct {
	// Method 是完整方法名。
	Method string `json:"method"`
	// Effect 是 "read" 或 "write"。
	Effect string `json:"effect"`
	// Available 表示当前是否可真正执行。
	Available bool `json:"available"`
	// Reason 在不可用时给出一句话原因。
	Reason string `json:"reason,omitempty"`
}

// Blocker 是一条阻塞写能力的缺口（结构化，供 UI 如实展示）。
type Blocker struct {
	// Kind 是缺口类别："root_action_shape" 或 "file_write_class" 或 "privilege_channel"。
	Kind string `json:"kind"`
	// Need 是缺失的具体条目（命令名或目录类别）。
	Need string `json:"need"`
	// Why 是为什么缺它就不能写。
	Why string `json:"why"`
	// NextStep 是可执行的下一步（人话 + 代码位置）。
	NextStep string `json:"next_step"`
}

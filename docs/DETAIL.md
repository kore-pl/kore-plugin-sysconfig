# 系统设置插件（sysconfig）详细说明

> 版本 0.1.0 · 深度等级 **basic** · `lifecycle: lazy` · `protocol: kore.plugin.v1`

## 1. 这个插件解决什么问题

面板要能「管理服务器」，最基础的一层是**系统级设置**：机器叫什么名字、在哪个时区、swap 够不够、
hosts 有没有配对、内核参数调没调、盘挂在哪。这类配置此前散落在 SSH 与文档里，用户得记一堆命令。

本插件把这些收进面板，并且**如实告诉你哪些现在能改、哪些还不能改、为什么**。

## 2. 能力现状（诚实口径）

### 2.1 只读：全部可用

| 方法 | 返回什么 | 数据来源 |
| --- | --- | --- |
| `overview` | 主机身份 + CPU + 内存/Swap + 分区 + 负载 | `/proc/{sys,uptime,loadavg,meminfo,cpuinfo,mounts,partitions}`、`/etc/os-release` |
| `hostname.get` | 主机名、FQDN、是否可写 | `/proc/sys/kernel/hostname` |
| `timezone.get` | 时区、本地时间、UTC 偏移、NTP 三态、时区白名单 | `/etc/localtime` 软链、`/etc/timezone`、`/run/systemd/timesync/synchronized` |
| `swap.get` | swap 清单、swappiness、创建上限、数据根 | `/proc/swaps`、`/proc/sys/vm/swappiness` |
| `hosts.get` | 条目列表（行号/IP/主机名/注释/受控块） | `/etc/hosts` |
| `sysctl.get` | 白名单参数值 + 只读观测项 | `/proc/sys/**` |
| `disk.list` | 挂载清单 + 未挂载分区候选 | `/proc/mounts`、`/proc/partitions`、`statfs` |
| `capabilities` | 能力矩阵 + 阻塞项 | 运行时自检（`pluginapi.ValidateRootAction`） |

**只读路径的三条设计约束**：不依赖 root、不调外部命令、不启动子进程。
因此它在低权、无 systemd、容器里都能用——这也让它成为「面板装好就能看到机器状态」的第一屏数据源。

### 2.2 写入：参数校验完整，执行受阻

8 个写方法的处理顺序固定为三步：

1. **参数校验**（`E_INVALID`）：所有输入在此定形。非法即拒，给可读原因（用户改参数就能修）。
2. **通道闸门**（`E_UNSUPPORTED`）：宿主协议层没有受控通道时如实拒绝（升级内核才能修）。
3. **执行**：通道就绪后在此调用内核 root-action / file_write。**当前不可达，因此不写占位实现。**

先校验后拒是有意的：参数错误与能力缺失是两类问题，混在一起会让用户对着改不动的错误反复重试。

### 2.3 为什么写不了（硬约束，不是取舍）

`ADR-0018` 规定插件进程永不获得 root；需要 root 的动作只能声明成 `root_actions`，
由内核按**受控命令形状**（`ADR-0022` 的 `RootCommandPolicies`）代理执行；
写宿主文件只能经**受控文件类别**（`ADR-0028` 的 `FileWritePrefixClasses`）。

两张表都在 `pkg/pluginapi/`，插件无法扩充。本插件需要的 `hostnamectl` / `timedatectl` /
`sysctl` / `mount` / `umount` / `swapon` 形状，与 `/etc/hosts`、`/etc/sysctl.d/`、`/etc/fstab`
的文件类别，**当前都不在表内**（用 `pluginapi.ValidateRootAction` 实测得出，不是读文档猜的）。

于是两条路都堵死：
- 直接写 `/etc/hosts` → 插件是 `kore-sysconfig` 低权用户，DAC 拒绝；
- 声明 `root_actions` 让内核代跑 → 形状不在白名单，内核安装期校验直接拒绝，**插件根本装不上**。

所以本插件选择：**不声明、不假装、写方法返回 `E_UNSUPPORTED` + 补齐路径**。
`sysconfig.capabilities` 会逐条列出缺什么、由谁在哪个文件补、补完怎么生效。

## 3. 补齐路径（给内核 owner）

按规定，扩充写面必须走 ADR。三条互不替代的工作：

1. **命令形状**：在 `pkg/pluginapi/rootpolicy.go` 的 `RootCommandPolicies` 增加
   `hostnamectl`（只 `set-hostname` + 主机名形状）、`timedatectl`（只 `set-timezone` + 白名单时区形状）、
   `sysctl`（只 `-w` + 白名单键 + 值形状）、`mount` / `umount`（设备 + 挂载点形状）、
   `swapon` / `swapoff`（仅 kore 自有目录内的 swap 文件）。新增命令须新增 ADR（`ADR-0022` 复审条件）。
2. **文件类别**：在 `FileWritePrefixClasses` 增加 `/etc/hosts`（内容策略：hosts 条目 allowlist）、
   `/etc/sysctl.d/`（内容策略：`kore-<plugin>-*.conf` + 白名单键值对）。
   `/etc/fstab` 是**追加语义**而非整文件替换，建议单独 ADR 并明确「只追加 kore 标注段 + 可回滚」。
3. **接线**：本插件把对应条目从 `writeRequirements` 移除（或让 `requirementMissing` 自然放行）、
   在 `info.json` 声明 `root_actions`、`requires_kore` 收窄到含该变更的内核版本、`depth_level` 升 `production`
   （并补 `tests/fault` 四类，本仓已有）。

**闸门是运行时自检**：上述任一补齐后，`ShapeBlockers()` 自动少一条、对应方法自动放行，
`Writable(method)` 返回 true，写执行路径才会被需要——届时才实现第 3 步。

## 4. 安全设计

| 面 | 措施 |
| --- | --- |
| 内核参数 | 白名单 14 项（`somaxconn` / `swappiness` / `file-max` 等性能项）；**无条件拒绝 `kernel.*` 整族**（`core_pattern` 是提权面）、`vm.overcommit_memory`、`ip_forward` 等边界项 |
| 参数取值 | 整数按区间（`vm.swappiness` 0–100 等）；`ip_local_port_range` 单独校验「两个端口 + 前 < 后」 |
| 主机名 | RFC 1123（每段 1–63、总 ≤253、首尾非连字符）；`hostnamectl` 静态名额外禁点、≤64 |
| 时区 | IANA 白名单 30 个常用时区，不在表内一律拒（防把系统设成冷门时区） |
| hosts | IP 用 `net.ParseIP`；非法 IP 的行**保留展示**但标原因（不静默吞行） |
| swap | 文件只能在 `KORE_STATE_DIR/swap` 内（零侵入）；大小 64 MB–2 GiB |
| 挂载 | 设备限 `/dev/` 单层或两级白名单子目录（`mapper`/`disk`/`dm`/`md`/`vg`，兼容 LVM） |
| 卸载 | 拒 `\` `/usr` `/var` `/etc` `/boot` `/home` `/tmp` `/proc` `/sys` `/dev` `/run` `/opt` 及其**上级** |
| 注入 | 路径禁 `..`、禁控制字符；`sysctl` 键只按白名单转路径；argv 不经 shell |
| 伪成功 | `TestWriteMethodsNeverSucceed` 遍历全部写方法断言「合法参数也不得成功」 |

## 5. 数据与零侵入

- 插件自身**不写任何文件**（只读设计）；`KORE_STATE_DIR` 只用于计算 swap 文件落盘根。
- 不写 `/etc`、`/var/lib`、`/var/log`、`/run`；不建用户、不建 unit、不起常驻任务。
- 无 ticker、无后台 goroutine：每次调用是「读一次伪文件 + 返回」（满足 G-19 空闲 CPU ≈0）。

## 6. 测试布局

```
internal/sysconfig/   解析器 / 校验器 / 闸门 / 方法（含 fixture 驱动的单元测试）
tests/boundary/       并发（-race 目标）/ 畸形输入 / 注入尝试 / 超限载荷
tests/fault/          四类：kill -9 / 超时 / 磁盘满 / cgroup 压力
tests/e2e/            真机 /proc 只读验证 + 「真机上写也全被拦」断言
```

## 7. 已知限制

1. **写面未实现**（见 §2.3）：这是本插件最显眼的限制，也是 `depth_level=basic` 的唯一原因。
2. **NTP 三态**：只识别 systemd-timesyncd 的同步标记；chrony/ntpd 的同步状态不做 socket 查询（那需要额外协议实现），此时如实返回 `unknown`。
3. **物理核数**：容器/VM 不暴露 `physical id`/`core id` 时退回逻辑核数，不假装精确。
4. **非 Linux**：显式 `E_UNSUPPORTED`（macOS/Windows 等价能力未验证，不做静默降级）。
5. **IPv6 挂载**：`disk.list` 候选来自 `/proc/partitions`，不含网络块设备（NBD/iSCSI）。

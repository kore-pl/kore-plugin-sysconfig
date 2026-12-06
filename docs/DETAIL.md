# 系统设置插件（sysconfig）详细说明

> 版本 0.3.0 · 深度等级 **production** · `lifecycle: lazy` · `protocol: kore.plugin.v1`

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

### 2.2 写入：0.2.0 起已真实可用

写方法的处理顺序固定为四步：

1. **参数校验**（`E_INVALID`）：所有输入在此定形。非法即拒，给可读原因（用户改参数就能修）。
2. **通道闸门**（`E_UNSUPPORTED` / `E_NEED_ROOT`）：宿主协议层或提权通道缺失时如实拒绝（升级内核或提权才能修）。
3. **执行**：经内核 root-action 通道（低权）或 root 直跑执行受控 argv，用户值走受控 Tail。
4. **回读校验**：执行后重读 `/proc/sys`、时区、`/proc/swaps`、`/proc/self/mountinfo`，
   未生效返回 `E_UPSTREAM` —— 不把「命令退出 0」当作已生效。

先校验后拒是有意的：参数错误与能力缺失是两类问题，混在一起会让用户对着改不动的错误反复重试。

### 2.3 权限路径（0.2.0 已打通）

`ADR-0018` 规定插件进程永不获得 root；需要 root 的动作只能声明成 `root_actions`，
由内核按**受控命令形状**（`ADR-0022` 的 `RootCommandPolicies`）代理执行；
写宿主文件只能经**受控文件类别**（`ADR-0028` 的 `FileWritePrefixClasses`）。

两张表都在 `pkg/pluginapi/`，插件无法扩充。[ADR-0073](./DECISIONS/0073-host-admin-root-surface.md)
在内核工作树里新增了 `hostnamectl` / `timedatectl` / `sysctl` / `mount` / `umount` /
`swapon` / `swapoff` 七个形状与 `sysctl.conf.d` 类别。此前阻断本插件写面的两条事实均已解除：

1. ~~**SDK 未发布**~~ → **已解除（0.2.0）**：`pkg/pluginapi` 发布 `v0.5.0`，含上述全部命令与类别；
   本插件 `go.mod` 随之升到 `v0.6.0`，`requires_kore` 收紧为 `>=0.1.15 <0.2.0`。
2. ~~**形状无受控 Tail**~~ → **已解除（ADR-0073 增补 2026-12-02）**：每个写动词新增
   「固定头 + Tail 走 `shapeWritableServiceUnit` / 受控值形状」一组，用户值可以合法传入；
   受保护目标（`kernel.*` 整族、系统关键挂载点、swap 目录外路径等）在**形状层**照样拒绝。

因此本插件 0.2.0 起 7 类写能力真实执行并回读校验，`depth_level` 升 `production`，
`info.json` 声明 10 条 `root_actions`（7 个命令 + 3 个受控块写）。
`sysconfig.capabilities` 仍按**运行期真实判定**逐层给出原因：形状齐备 + 已接线 + root/通道
三者都满足才报 `writable=true`。

### 2.4 hosts / fstab 为什么不落（类名口径）

本插件 0.1.0 曾用 `hosts.file` / `swap.fstab.d` 两个类别名，它们是**虚构的**（内核从未收录）。
`/etc/hosts` 与 `/etc/fstab` 是固定单文件，而现有 `file_write` 模型只做「目录 + 强制后缀 +
整文件替换」；唯一能填的 `Dir` 是 `/etc/`，那等于把**任意 `/etc/*.conf`** 纳入全局写白名单
（ADR-0073 §3.4 明确否决）。0.1.1 起删除这两个类名，统一披露为「待内核扩
`internal/core/filewrite` 文件模型（单文件语义 + 受控块合并 + 块级回滚），并另出 ADR」。

## 3. 补齐路径（给内核 owner）

按规定，扩充写面必须走 ADR。三条互不替代的工作：

1. **命令形状 + 受控 Tail**：在 `pkg/pluginapi/rootpolicy.go` 的 `RootCommandPolicies` 增加
   `hostnamectl`（`set-hostname <fqdn>`）、`timedatectl`（`set-timezone <IANA-tz>`）、
   `sysctl`（`-w <白名单键>=<值>`）、`mount` / `umount`（设备 + 受控挂载点）、
   `swapon` / `swapoff`（仅 kore 自有目录内的 swap 文件），并给每个形状补**受控 Tail**
   （每参数单独形状校验），否则用户值无法传入。新增命令须新增 ADR（`ADR-0022` 复审条件）。
2. **文件类别**：`sysctl.conf.d` 已在 ADR-0073 落地（`/etc/sysctl.d/`、`.conf`、
   `kore-<plugin>-*.conf`、内容策略 `host.sysctl.v1`）；发布含该类别的新 pluginapi 版本后本插件
   即可声明。`/etc/hosts` 与 `/etc/fstab` 是**固定单文件 / 追加语义**，需先扩
   `internal/core/filewrite` 文件模型并单独出 ADR（ADR-0073 §6 复审条件 3），本轮不落。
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

# Changelog

## [Unreleased]

## [0.3.2] - 2026-12-24

- 抬 `requires_kore` 上界至 `<0.3.0`，兼容内核 0.2.0；按 RELEASE.md §1 因 `info.json` 改变 dist sha 做 patch bump

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## 0.3.1 (2026-12-07)

- fix(errors): 三条写校验文案补「怎么办」指引——受控块超限、fstype 不支持、挂载选项越界
  的引导语前置，并保留实际传入值便于排查（G-33 A3）。

## [0.2.0] - 2026-12-04

### Added

- **解除主机管理写能力的结构性阻塞**：`hostname.set` / `timezone.set` / `sysctl.set` /
  `swap.set`（enable/disable） / `disk.mount` / `disk.umount` 落地真实执行路径——
  root 直跑或低权经内核 root-action 通道，参数走 ADR-0073 受控 Tail（hostname / 时区 /
  `k=v` / 设备 / 挂载点 / kore 交换文件路径），执行后**回读** `/proc/sys`、时区、
  `/proc/swaps`、`/proc/self/mountinfo` 校验，未生效返回 `E_UPSTREAM`。
- **SDK 升级**：`pkg/pluginapi` v0.4.0 → v0.5.0（ADR-0073 Tail 形状随该版本发布）；
  `requires_kore` 收紧为 `>=0.1.15 <0.2.0`。
- `info.json` 声明 7 条 `root_actions`（hostnamectl / timedatectl / sysctl / swapon /
  swapoff / mount / umount）与 `depth_level: production`。
- `rootaction_client.go`：UDS + bearer 的 root-action 客户端（与 service / firewall 同口径）。

### Changed

- `sysconfig.capabilities` 与各 `*.get` 的 `writable` 改为运行期真实判定：
  「协议形状 + 本插件已接线 + root/通道」三者齐备才为 true；不可用时逐层给原因。
- `gate.go` 注释与测试同步到当前事实（不再声称「SDK 未发布 / Tail=0」）。

### Security

- 宿主保护仍在形状层：`kernel.*`、`vm.overcommit*`、`net.ipv4.ip_forward` 等高风险
  参数无形状可匹配；关键挂载点与整盘设备在执行前拒绝。
- `hosts.set` / `sysctl.persist` / `swap create/remove` 未接线，继续 `E_UNSUPPORTED`，
  不虚构文件写类别、不返回空成功。

## [0.1.1] - 2026-12-02

### Changed

- **写通道闸门精确化（无能力解除）**：写方法仍全部返回 `E_UNSUPPORTED`，**未解除任何写能力**。
  本次只把「为什么不可写」从泛泛的「宿主未提供通道」升级为可复核的精确证据链。
  - 新增**受控 Tail 探测**：内核执行路径是 `append(声明 argv, 请求 args...)` 后再过
    `ValidateRootAppendedArgv`。ADR-0073 新增的 7 个命令形状（`hostnamectl` / `timedatectl` /
    `sysctl` / `mount` / `umount` / `swapon` / `swapoff`）**全部 `Tail=0`**，即禁止任何追加参数——
    主机名 / 时区 / 挂载点这类**用户值无处可放**。只把值写死进 `info.json` 的 `argv` 是伪实现，
    因此这类方法按「缺受控 Tail」判阻塞，而不是按「命令名不在白名单」笼统报错。
  - 拒绝原因**逐条指向 ADR-0073**（`docs/DECISIONS/0073-host-admin-root-surface.md`）与具体补齐路径，
    不再让用户/维护者对着一句「宿主未提供」猜。
- **类名口径对齐 ADR-0073 §3.4（删除两个虚构类名）**：`hosts.file` 与 `swap.fstab.d` 是 0.1.0
  自造的类别名，内核从未收录。ADR-0073 §3.4 明确否决为 `/etc/hosts`、`/etc/fstab` 造类别：
  现有 `file_write` 模型只做「目录 + 强制后缀 + 整文件替换」，固定单文件唯一能填的 `Dir` 是
  `/etc/`，那等于把**任意 `/etc/*.conf`** 纳入全局写白名单（真放宽）。现在：
  - 实际引用的类别只有内核已落地的 **`sysctl.conf.d`**（`/etc/sysctl.d/`、`.conf`，
    文件名 `kore-<plugin>-*.conf`），它本就在 `AllowedPrefixesV1` 内，**不扩大写边界**；
  - hosts / fstab 改为披露「**待内核扩 `internal/core/filewrite` 文件模型**（单文件语义 +
    受控块合并 + 块级回滚），并另出 ADR」，**不再虚构类名**。

### Fixed

- `capabilities` 的 `blockers` 分类新增 `root_action_tail`（命令已进表但无追加面）与
  `file_write_model`（需扩内核文件模型），旧的 `file_write_class` 保留用于真实类别缺失。

### Notes

- **本版本没有解除任何写能力**，`depth_level` 仍为 `basic`、`root_actions` 仍为空、
  `requires_root` 仍为 `false`。理由见上：ADR-0073 的形状只存在于内核**工作树本地提交**
  （未打 tag、未 push），本插件钉的 `pluginapi v0.4.0` 不含这些形状与类别；即便 SDK 发布，
  `Tail=0` 仍使「用户传值」不可行。补齐后再按正常流程声明 `root_actions` 并 bump `requires_kore`。
- `TestWriteMethodsNeverSucceed` 等「不得伪成功」红线断言保持不变并继续常驻。

## [0.1.0] - 2026-12-01

### Added

- **只读能力面（全部真实可用，8 个方法）**
  - `sysconfig.overview`：主机名 / OS / 内核 / 架构 / 运行时长 / CPU 型号与核数 / 内存与 Swap / 各分区用量 / 负载。
  - `sysconfig.hostname.get`：当前主机名与 FQDN 推断。
  - `sysconfig.timezone.get`：时区（软链推断）/ 本地时间 / UTC 偏移 / NTP 三态 / 30 个常用时区白名单。
  - `sysconfig.swap.get`：swap 设备与文件清单、swappiness、可创建上限、数据根。
  - `sysconfig.hosts.get`：`/etc/hosts` 解析为条目（行号 / IP / 主机名 / 注释 / 受控块标记）。
  - `sysconfig.sysctl.get`：14 项白名单参数当前值 + 只读观测项（`kernel.*` / `ip_forward` 等）。
  - `sysconfig.disk.list`：挂载清单（含只读标记与选项）+ 未挂载分区候选。
  - `sysconfig.capabilities`：能力矩阵 + 阻塞项与补齐路径。
- **写入能力面（参数校验完整，执行按 ADR-0023 / ADR-0018 受阻）**
  - 8 个写方法：`hostname.set` / `timezone.set` / `swap.set` / `hosts.set` /
    `sysctl.set` / `sysctl.persist` / `disk.mount` / `disk.umount`。
  - 三者顺序固定：参数校验（`E_INVALID`）→ 通道闸门（`E_UNSUPPORTED`）→ 执行（当前不可达）。
  - 闸门是**运行时自检**：用 `pluginapi.ValidateRootAction` 与 `FileWritePrefixClasses` 探测宿主协议层，
    内核补齐后自动放行，不需要改判定逻辑。
- **安全边界**：`sysctl` 白名单拒绝 `kernel.*` 整族；swap 文件限插件数据根内；
  `disk.umount` 拒关键挂载点及其上级；全部输入显式校验（IP / 主机名 / 时区 / 路径 / 控制字符）。

### Notes

- `depth_level` 如实声明 **basic**：写面受宿主协议层限制未实现，不冒充 production。
- 不声明 `root_actions`：宿主没有对应受控形状，声明会导致内核安装期校验拒绝（插件装不上）。
- 零侵入：不写安装目录外任何路径、不建用户 / unit、无常驻任务、无 ticker、无后台 goroutine。

### Tests

- `internal/sysconfig`：解析器 / 校验器 / 闸门 / 方法，fixture 驱动的单元测试（含畸形输入与注入尝试）。
- `tests/boundary`：并发（`-race` 目标）/ 畸形 params / 注入 / 超限载荷。
- `tests/fault`：四类故障注入（kill -9 / 超时 / 磁盘满 / cgroup 压力）。
- `tests/e2e`：真机 `/proc` 只读验证 + 「真机上写也全被拦」断言。

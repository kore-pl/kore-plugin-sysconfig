# kore-plugin-sysconfig

语言：[简体中文](docs/DETAIL.md) · [English](docs/DETAIL.en.md)

kore 的 **系统设置插件**（面板基础能力补位：主机名 / 时区 / Swap / hosts / 内核参数 / 磁盘挂载）。
`info.json.depth_level = "basic"`、`lifecycle = "lazy"`。**深度等级如实声明为 basic 的原因写在下面第一节，不掩盖。**

## 定位与边界（先说清楚做什么、不做什么）

面板的「管理服务器」基础能力里，系统级设置（主机名、时区、swap、hosts、内核参数、磁盘挂载）是**必需项**。
本插件补的就是这一块，并把「哪些能做、哪些暂时做不了、为什么」写在接口里，而不是让用户点了按钮才发现失败。

### 能力分两层，状态不同

| 层 | 方法 | 当前状态 |
| --- | --- | --- |
| **只读** | `overview` / `hostname.get` / `timezone.get` / `swap.get` / `hosts.get` / `sysctl.get` / `disk.list` / `capabilities` | **全部真实可用**，读 `/proc` 与 `/etc`，不依赖 root、不调外部命令、不起子进程 |
| **写入** | `hostname.set` / `timezone.set` / `swap.set`（enable/disable） / `sysctl.set` / `disk.mount` / `disk.umount` | 已接线：低权进程经内核 root-action 执行（ADR-0073 受控 Tail），执行后回读宿主状态，未生效返回 `E_UPSTREAM`，**绝不伪成功** |
| **写入（仍受限）** | `hosts.set` / `sysctl.persist` / `swap.set`（create/remove） | 需要单文件受控块写入与 mkswap/fallocate，本版本未接线，返回 `E_UNSUPPORTED` + 可读下一步 |

### 为什么写面做不了（这不是偷懒，是硬约束）

[ADR-0018](https://github.com/kore-pl/kore/blob/main/docs/DECISIONS/0018-privilege-model.md) 规定**插件进程永不获得 root**：
需要 root 的动作只能声明成 `info.json` 的 `root_actions`，由内核按**受控命令形状**代理执行
（[ADR-0022](https://github.com/kore-pl/kore/blob/main/docs/DECISIONS/0022-root-command-shapes.md) 的 `RootCommandPolicies`）；
写宿主文件只能经**受控文件类别**（[ADR-0028](https://github.com/kore-pl/kore/blob/main/docs/DECISIONS/0028-controlled-file-write.md) 的 `FileWritePrefixClasses`）。
两张表都在内核协议层 `pkg/pluginapi/`，插件无法扩充。

本插件需要的通道与现状（**结论由 `pluginapi.ValidateRootAction` / `RootCommandPolicies` /
`FileWritePrefixClasses` 实测，不是猜测**）：

| 需要 | 用途 | 宿主协议层现状（本插件钉的 SDK v0.4.0） |
| --- | --- | --- |
| `hostnamectl set-hostname <name>` | 改主机名 | 命令形状不存在；即便存在也**无受控 Tail**（用户传不了值） |
| `timedatectl set-timezone <tz>` | 改时区 | 同上 |
| `sysctl -w <key>=<value>` | 改内核参数 | 同上 |
| `mount` / `umount` | 挂载 / 卸载 | 同上 |
| `swapon` / `swapoff` | 启停 swap | 同上 |
| `file_write` 类别 `sysctl.conf.d` | 持久化内核参数 | 类别不存在（内核工作树已加，SDK 未发布） |
| `/etc/hosts`、`/etc/fstab` | 固定单文件写 | **无对应文件模型**：现有 `file_write` 只做「目录 + 后缀 + 整文件替换」，唯一能填的 `Dir` 是 `/etc/`，等于放开任意 `/etc/*.conf`（ADR-0073 §3.4 否决） |

**为什么不能靠「把命令名加进白名单」就解开**：[ADR-0073](https://github.com/kore-pl/kore/blob/main/docs/DECISIONS/0073-host-admin-root-surface.md)
在内核工作树新增了上述 7 个命令形状，但它们的**受控 Tail 全为空**（`Tail=0`），
即声明 `argv` 之后**禁止任何追加参数**。而内核执行路径是
`append(声明 argv, 请求 args...)` 后再过 `ValidateRootAppendedArgv`——
主机名 / 时区 / 挂载点这些**用户值只能在请求 args 里给**。于是只有两条路：
把值写死进 `info.json` 的 `argv`（伪实现，改不了任何东西），或在执行期被内核拒绝。
本插件选**第三条：如实报不可用**。

因此：**不声明**这些 `root_actions`（声明了过不了内核 schema 校验、装不上），
写方法返回 `E_UNSUPPORTED`，并在 `sysconfig.capabilities` 里逐条列出缺什么、
由谁在哪个文件补齐。**闸门是运行时自检**——内核补齐受控 Tail 并发布 SDK 后，
本插件声明 `root_actions` + bump `requires_kore` 即自动放行，不需要改判定逻辑。

## 方法表

| 方法（全名 / 裸名） | 行为 |
| --- | --- |
| `sysconfig.overview` / `overview` | 主机名 / OS / 内核 / 架构 / 运行时长 / CPU 型号与核数 / 内存与 Swap / 各分区用量 / 负载 |
| `sysconfig.hostname.get` / `hostname.get` | 当前主机名 + FQDN 推断；`writable` 与 `blocked_reason` 如实标注 |
| `sysconfig.timezone.get` / `timezone.get` | 时区（软链推断）/ 本地时间 / UTC 偏移 / NTP 三态 / 常用时区白名单 |
| `sysconfig.swap.get` / `swap.get` | swap 设备与文件清单、swappiness、可创建上限、数据根 |
| `sysconfig.hosts.get` / `hosts.get` | `/etc/hosts` 解析为条目（行号 / IP / 主机名 / 注释 / 是否受控块） |
| `sysconfig.sysctl.get` / `sysctl.get` | 白名单参数当前值 + 只读观测项（`kernel.*` / `ip_forward` 等只展示不可改） |
| `sysconfig.disk.list` / `disk.list` | 挂载清单（含只读标记与选项）+ 未挂载分区候选 |
| `sysconfig.capabilities` / `capabilities` | 能力矩阵：每个方法可用性 + 阻塞项与补齐路径 |
| `sysconfig.hostname.set` 等写方法 | 参数校验 → 闸门 → 受控执行 → 回读校验（未接线项仍 `E_UNSUPPORTED`） |

## 安全设计

- **危险参数拒绝**：`sysctl` 白名单**不含 `kernel.*` 整族**（`kernel.core_pattern` 是经典提权面：改它配合崩溃进程即可让内核以 root 执行任意程序），也不含 `vm.overcommit_memory`、`net.ipv4.ip_forward` 等改变安全边界的键。
- **零侵入**：swap 文件只允许落在插件数据根（`KORE_STATE_DIR/swap`），越界即拒；不写任何安装目录外路径。
- **不许把系统卸掉**：`disk.umount` 拒绝 `/` `/usr` `/var` `/etc` `/boot` `/home` `/tmp` 等关键挂载点及其**上级**。
- **注入面**：所有输入显式校验（IP 用 `net.ParseIP`、主机名按 RFC 1123、路径禁 `..`、控制字符拒绝）；`sysctl` 键只按白名单转路径。
- **不伪成功**：任何写请求在写面未实现时**不得**返回成功——`TestWriteMethodsNeverSucceed` 是常驻红线断言。

## 依赖

唯一依赖 `github.com/pengtang1024/kore/pkg/pluginapi`（v0.4.0，含 `root_actions` schema 自检与形状校验），其余全部标准库。
不 import `kore/internal/*`，不提交 `go.work` 与跨仓 `replace`。

## 验证

```bash
make check    # gofmt → go vet → go test ./... → race（tests/boundary 加 -race）
make build    # 静态构建 bin/sysconfig
make dist     # 确定性打包 dist/sysconfig-<ver>.tar.gz（连跑两次 sha 必须相同）
```

<!-- oss:begin -->
## 开源与贡献

[![CI](https://github.com/kore-pl/kore-plugin-sysconfig/actions/workflows/ci.yml/badge.svg)](https://github.com/kore-pl/kore-plugin-sysconfig/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go 1.26](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)

本仓库是 **kore** 的 `系统设置插件`（id `sysconfig`），独立仓库、独立版本线、独立 CI：GitHub Actions 只手动触发（`workflow_dispatch`），按版本 tag 自动触发在 Gitea Actions（`.gitea/workflows/ci.yml`，push `v*` + 手动）。内核与协议见 [kore](https://github.com/kore-pl/kore)。

- **许可**：MIT（inbound = outbound，不要求 CLA）；提交用 `git commit -s` 签 DCO。
- **贡献**：[CONTRIBUTING.md](CONTRIBUTING.md)（构建、门禁、发版、边界）。
- **安全**：[SECURITY.md](SECURITY.md)——漏洞不要开公开 issue。
- **行为准则**：[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。
- **兼容性**：`protocol: kore.plugin.v1` · `requires_kore: >=0.1.0 <0.2.0` · `lifecycle: lazy` · 深度等级 `basic`。
- **验证方式**：本地 `make check` 优先（GitHub CI 只手动触发，Gitea CI 按版本 tag 触发；发布前 `make dist` 连跑两次核对 sha 一致）。
- **发布产物**：`make dist` → `dist/sysconfig-0.1.1.tar.gz` + `.sha256`（位级可复现，连跑两次 sha 相同）。
- **相关仓库**：[索引 kore-plugins](https://github.com/kore-pl/kore-plugins) · [协议文档](https://github.com/kore-pl/kore/blob/main/docs/PLUGIN-PROTOCOL.md) · [SDK 指南](https://github.com/kore-pl/kore/blob/main/docs/PLUGIN-SDK.md)

<!-- oss:end -->

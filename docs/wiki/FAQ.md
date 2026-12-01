# FAQ

## 为什么「修改主机名」按钮是灰的？

不是 bug，是权限模型限制。插件进程永远不是 root（ADR-0018），改主机名必须由内核用
`hostnamectl` 代跑；而内核的受控命令形状表（ADR-0022）目前没有 `hostnamectl`。
声明了会导致插件装不上，所以选择如实禁用并标注原因。

## 那什么时候能用？

内核在 `pkg/pluginapi/rootpolicy.go` 补齐对应形状（并按 ADR-0022 的复审条件新增 ADR）后，
本插件升级并声明 `root_actions` 即可。判定是运行时自检，不需要改插件逻辑。
完整清单见 `sysconfig.capabilities` 的 `blockers` 字段。

## 为什么 `kernel.*` 参数只能看不能改？

`kernel.core_pattern` 这类参数可让内核以 root 执行任意程序，是经典提权面。
本插件白名单**整族排除** `kernel.*`，只开放性能类参数（`net.core.*`、`vm.swappiness`、`fs.file-max` 等）。

## 能卸载 `/usr` 吗？

不能。`disk.umount` 拒绝 `/`、`/usr`、`/var`、`/etc`、`/boot`、`/home`、`/tmp`、`/proc`、`/sys`、
`/dev`、`/run`、`/opt` 及其上级——卸载这些会让系统立即不可用。

## NTP 显示「未知」是什么意思？

本插件只识别 systemd-timesyncd 的同步标记文件。用 chrony/ntpd 时没有该标记，
如实返回 `unknown` 而不是猜成「未同步」（那会让人去修一个没坏的东西）。

## macOS / Windows 能用吗？

不能。非 Linux 平台显式返回 `E_UNSUPPORTED`，不做静默降级。

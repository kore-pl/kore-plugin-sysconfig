# 系统设置插件（sysconfig）

kore 面板的系统级设置能力：主机名、时区、Swap、hosts、内核参数、磁盘挂载。

- [安装](Installation.md) · [使用](Usage.md) · [配置](Configuration.md) · [FAQ](FAQ.md) · [变更记录](Changelog.md)
- 详细设计：[docs/DETAIL.md](../DETAIL.md)

**当前状态**：只读能力（系统概览、主机名、时区、Swap、hosts、内核参数、挂载清单）全部可用；
写入能力因宿主协议层缺受控通道而返回 `E_UNSUPPORTED`，详见 [FAQ](FAQ.md)。

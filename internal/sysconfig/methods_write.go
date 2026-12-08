package sysconfig

import (
	"encoding/json"
	"net"
	"strings"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件是**写方法**的实现。
//
// 每个写方法的处理顺序固定为三步，顺序不可调换：
//  1. **参数校验**（E_INVALID）：所有输入在这一步定形，非法即拒，给出可读原因；
//  2. **写通道闸门**（E_UNSUPPORTED）：宿主协议层没有受控通道时如实拒绝，不伪成功；
//  3. **执行**（当前不可达）：通道就绪后在此调用内核 root-action / file_write。
//
// 先校验后拒的理由：参数错误应当归 E_INVALID（用户改参数就能修），
// 而通道缺失归 E_UNSUPPORTED（升级内核才能修）——两者混在一起会让用户
// 对着一个改不动的错误反复重试。
//
// **当前所有写方法都止步于第 2 步**（gate.go 已用 SDK 实测证明宿主的命令形状表
// 与 file_write 类别表都不含本插件需要的条目）。第 3 步的执行代码一律不写占位
// 空实现——没有实现就不留"看起来会执行"的代码路径（AGENTS 第 7 条）。

// paramString 从 params 里取一个字符串字段；缺失返回空串。
func paramString(params map[string]json.RawMessage, key string) (string, *pluginapi.Error) {
	raw, ok := params[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", invalid("请把该字段写成字符串形式，例如 \"web-01\"（字段名：" + key + "）")
	}
	return value, nil
}

// paramBool 从 params 里取一个布尔字段；缺失返回 false。
func paramBool(params map[string]json.RawMessage, key string) (bool, *pluginapi.Error) {
	raw, ok := params[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, invalid("请把该字段写成布尔值 true 或 false（字段名：" + key + "）")
	}
	return value, nil
}

// decodeObject 把 params 反序列化为键值对（只做一层，值保持原始 JSON）。
func decodeObject(raw json.RawMessage) (map[string]json.RawMessage, *pluginapi.Error) {
	if len(raw) == 0 || string(raw) == "null" {
		return map[string]json.RawMessage{}, nil
	}
	if raw[0] != '{' {
		return nil, invalid("请求参数必须是 JSON 对象，请检查调用格式")
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, invalid("请求参数解析失败，请检查 JSON 格式: " + err.Error())
	}
	return fields, nil
}

// callHostnameSet 处理 hostname.set。
func (r *Runtime) callHostnameSet(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.hostname.set")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	hostname, perr := paramString(fields, "hostname")
	if perr != nil {
		return nil, perr
	}
	if reason := validateStaticHostname(hostname); reason != "" {
		return nil, invalid(reason)
	}
	// 第 2 步：通道闸门（当前必拦）。
	if perr := r.writeBlocked("sysconfig.hostname.set"); perr != nil {
		return nil, perr
	}
	output, perr := r.execRoot("hostnamectl-set-hostname", []string{hostname})
	if perr != nil {
		return nil, perr
	}
	if perr := r.verifyHostname(hostname); perr != nil {
		return nil, perr
	}
	return r.receipt("sysconfig.hostname.set", map[string]string{"hostname": hostname}, output)
}

// callTimezoneSet 处理 timezone.set。
func (r *Runtime) callTimezoneSet(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.timezone.set")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	zone, perr := paramString(fields, "timezone")
	if perr != nil {
		return nil, perr
	}
	if reason := validateTimezone(zone); reason != "" {
		return nil, invalid(reason)
	}
	if perr := r.writeBlocked("sysconfig.timezone.set"); perr != nil {
		return nil, perr
	}
	output, perr := r.execRoot("timedatectl-set-timezone", []string{zone})
	if perr != nil {
		return nil, perr
	}
	if perr := r.verifyTimezone(zone); perr != nil {
		return nil, perr
	}
	return r.receipt("sysconfig.timezone.set", map[string]string{"timezone": zone}, output)
}

// callSwapSet 处理 swap.set（动作：create / enable / disable / remove）。
func (r *Runtime) callSwapSet(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.swap.set")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	action, perr := paramString(fields, "action")
	if perr != nil {
		return nil, perr
	}
	// swapPath 保存 enable/disable 要操作的交换文件路径（create 也解析，便于校验）。
	var swapPath string
	switch action {
	case "create":
		sizeMB, perr := paramInt64(fields, "size_mb")
		if perr != nil {
			return nil, perr
		}
		if reason := validateSwapSize(sizeMB); reason != "" {
			return nil, invalid(reason)
		}
		path, perr := paramString(fields, "path")
		if perr != nil {
			return nil, perr
		}
		if path != "" {
			if reason := validateSwapPath(path, r.dataRoot()); reason != "" {
				return nil, invalid(reason)
			}
		}
		persist, perr := paramBool(fields, "persist")
		if perr != nil {
			return nil, perr
		}
		_ = persist // fstab 持久化需要受控块写入，未接线
		swapPath = path
	case "enable", "disable", "remove":
		path, perr := paramString(fields, "path")
		if perr != nil {
			return nil, perr
		}
		if reason := validateSwapPath(path, r.dataRoot()); reason != "" {
			return nil, invalid(reason)
		}
		swapPath = path
	case "":
		return nil, invalid("缺少 action 字段，请指定 create / enable / disable / remove 之一")
	default:
		return nil, invalid("请改用合法动作：实际值 " + action + " 不被接受，请用 create / enable / disable / remove 之一")
	}
	if perr := r.writeBlocked("sysconfig.swap.set"); perr != nil {
		return nil, perr
	}
	switch action {
	case "enable":
		output, perr := r.execRoot("swapon-enable", []string{swapPath})
		if perr != nil {
			return nil, perr
		}
		if !r.swapActive(swapPath) {
			return nil, notApplied("swapon 返回成功但 " + swapPath + " 未出现在 /proc/swaps")
		}
		// 启用后写入 fstab 受控块，保证重启后仍生效。
		persisted, perr := r.persistFstab(swapPath, "", swapPath+" none swap defaults 0 0", false)
		if perr != nil {
			return nil, perr
		}
		return r.receipt("sysconfig.swap.set",
			map[string]string{"action": action, "path": swapPath, "active": "true", "persist": persisted}, output)
	case "disable":
		output, perr := r.execRoot("swapoff-disable", []string{swapPath})
		if perr != nil {
			return nil, perr
		}
		if r.swapActive(swapPath) {
			return nil, notApplied("swapoff 返回成功但 " + swapPath + " 仍在 /proc/swaps")
		}
		// 停用后从 fstab 受控块移除对应记录，避免下次启动挂载失败。
		persisted, perr := r.persistFstab(swapPath, "", "", true)
		if perr != nil {
			return nil, perr
		}
		return r.receipt("sysconfig.swap.set",
			map[string]string{"action": action, "path": swapPath, "active": "false", "persist": persisted}, output)
	default:
		return nil, unsupported("swap " + action + " 需要 mkswap/fallocate 与 fstab 受控块写入，本版本只开放对已有 kore 交换文件的 enable / disable；请在宿主终端完成 " + action)
	}
}

// callHostsSet 处理 hosts.set（整体替换受控块内容）。
func (r *Runtime) callHostsSet(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.hosts.set")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	entriesRaw, ok := fields["entries"]
	if !ok || len(entriesRaw) == 0 || string(entriesRaw) == "null" {
		return nil, invalid("缺少 entries 字段，请提供要写入的条目列表（每项含 ip 与 hostnames）")
	}
	var entries []struct {
		IP        string   `json:"ip"`
		Hostnames []string `json:"hostnames"`
		Comment   string   `json:"comment"`
	}
	if err := json.Unmarshal(entriesRaw, &entries); err != nil {
		return nil, invalid("entries 需为条目数组，请按 [{ip,hostnames}] 格式提供: " + err.Error())
	}
	// 受控块上限 32 行（内核 hosts.lines.v1 协议常量）；超过必须分批。
	if len(entries) > 32 {
		return nil, invalid("受控块单次最多写入 32 条条目，请分批提交：当前提交 " + itoa(len(entries)) + " 条")
	}
	writeEntries := make([]hostsWriteEntry, 0, len(entries))
	for index, entry := range entries {
		position := "第 " + itoa(index+1) + " 条："
		if net.ParseIP(strings.TrimSpace(entry.IP)) == nil {
			return nil, invalid(position + "IP 地址不合法（" + entry.IP + "）")
		}
		if len(entry.Hostnames) == 0 {
			return nil, invalid(position + "至少需要一个主机名")
		}
		if len(entry.Hostnames) > 32 {
			return nil, invalid(position + "单条最多绑定 32 个主机名")
		}
		for _, hostname := range entry.Hostnames {
			if reason := validateHostname(hostname); reason != "" {
				return nil, invalid(position + reason)
			}
			// 内核 hosts.lines.v1 只接受 [A-Za-z0-9.-]；下划线是本插件只读解析的宽松项，
			// 写面必须按内核策略收紧，否则会在内核侧被拒（E_INVALID 来自另一端，提示更差）。
			if strings.Contains(hostname, "_") {
				return nil, invalid(position + "受控块主机名只允许字母、数字、点和连字符：" + hostname)
			}
		}
		if len(entry.Comment) > 256 {
			return nil, invalid(position + "注释不能超过 256 个字符")
		}
		if strings.TrimSpace(entry.Comment) != "" {
			return nil, invalid(position + "受控块不支持行内注释（注释由内核块标记管理），请清空 comment 后重试")
		}
		writeEntries = append(writeEntries, hostsWriteEntry{
			IP: strings.TrimSpace(entry.IP), Hostnames: append([]string(nil), entry.Hostnames...),
		})
	}
	if perr := r.writeBlocked("sysconfig.hosts.set"); perr != nil {
		return nil, perr
	}
	body := hostsBody(writeEntries)
	if len(body) > 8*1024 {
		return nil, invalid("受控块内容超过 8 KiB，请减少条目后重试")
	}
	output, perr := r.execRootFileWrite("hosts-block-write", nil, body)
	if perr != nil {
		return nil, perr
	}
	// 命令成功 ≠ 生效：必须回读 /etc/hosts，确认受控块与提交内容逐行一致。
	if !blockMatches(r.readHostFile("etc/hosts"), r.opts.PluginID, body) {
		return nil, notApplied("/etc/hosts 受控块回读与提交内容不一致")
	}
	return r.receipt("sysconfig.hosts.set",
		map[string]string{"entries": itoa(len(writeEntries)), "path": "/etc/hosts"}, output)
}

// callSysctlSet 处理 sysctl.set（单参数，白名单内）。
func (r *Runtime) callSysctlSet(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.sysctl.set")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	key, perr := paramString(fields, "key")
	if perr != nil {
		return nil, perr
	}
	value, perr := paramString(fields, "value")
	if perr != nil {
		return nil, perr
	}
	if reason := validateSysctlValue(key, value); reason != "" {
		return nil, invalid(reason)
	}
	if perr := r.writeBlocked("sysconfig.sysctl.set"); perr != nil {
		return nil, perr
	}
	output, perr := r.execRoot("sysctl-write", []string{key + "=" + value})
	if perr != nil {
		return nil, perr
	}
	if perr := r.verifySysctl(key, value); perr != nil {
		return nil, perr
	}
	return r.receipt("sysconfig.sysctl.set", map[string]string{"key": key, "value": value}, output)
}

// callSysctlPersist 处理 sysctl.persist（把白名单参数写入 /etc/sysctl.d/ 受控文件）。
func (r *Runtime) callSysctlPersist(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.sysctl.persist")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	itemsRaw, ok := fields["items"]
	if !ok || len(itemsRaw) == 0 || string(itemsRaw) == "null" {
		return nil, invalid("缺少 items 字段，请提供要持久化的参数列表（每项含 key 与 value）")
	}
	var items []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(itemsRaw, &items); err != nil {
		return nil, invalid("items 需为 {key,value} 数组，请按该格式提供: " + err.Error())
	}
	if len(items) == 0 {
		return nil, invalid("items 不能为空，请至少提供一个可持久化的参数")
	}
	if len(items) > 64 {
		return nil, invalid("请分批提交：单次最多持久化 64 个参数，当前提交 " + itoa(len(items)) + " 个")
	}
	seen := make(map[string]struct{}, len(items))
	for index, item := range items {
		position := "第 " + itoa(index+1) + " 项："
		if reason := validateSysctlValue(item.Key, item.Value); reason != "" {
			return nil, invalid(position + reason)
		}
		if _, dup := seen[item.Key]; dup {
			return nil, invalid(position + "参数 " + item.Key + " 重复")
		}
		seen[item.Key] = struct{}{}
	}
	if perr := r.writeBlocked("sysconfig.sysctl.persist"); perr != nil {
		return nil, perr
	}
	// 每个参数一个独立 drop-in：删除/回滚只影响单个键，避免整文件重写放大风险。
	files := make([]string, 0, len(items))
	for _, item := range items {
		name := "kore-" + r.opts.PluginID + "-" + item.Key + ".conf"
		body := item.Key + " = " + item.Value + "\n"
		if _, perr := r.execRootFileWrite("sysctl-dropin-write", []string{name}, body); perr != nil {
			return nil, perr
		}
		relative := "etc/sysctl.d/" + name
		got := r.readHostFile(relative)
		if !strings.Contains(got, item.Key+" = "+item.Value) &&
			!strings.Contains(got, item.Key+"="+item.Value) {
			return nil, notApplied(relative + " 回读未找到 " + item.Key + "=" + item.Value)
		}
		files = append(files, relative)
	}
	return r.receipt("sysconfig.sysctl.persist",
		map[string]string{"keys": itoa(len(items)), "files": itoa(len(files))}, "")
}

// callDiskMount 处理 disk.mount。
func (r *Runtime) callDiskMount(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.disk.mount")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	device, perr := paramString(fields, "device")
	if perr != nil {
		return nil, perr
	}
	mountPoint, perr := paramString(fields, "mount_point")
	if perr != nil {
		return nil, perr
	}
	if reason := validateDevicePath(device); reason != "" {
		return nil, invalid(reason)
	}
	if reason := validateMountPoint(mountPoint); reason != "" {
		return nil, invalid(reason)
	}
	persist, perr := paramBool(fields, "persist")
	if perr != nil {
		return nil, perr
	}
	fstype, perr := paramString(fields, "fstype")
	if perr != nil {
		return nil, perr
	}
	options, perr := paramString(fields, "options")
	if perr != nil {
		return nil, perr
	}
	if persist {
		// 持久化必须知道真实文件系统；不能猜（写错 fstype 会导致下次启动挂载失败）。
		if !validFstabFS(fstype) || fstype == "swap" || fstype == "none" {
			return nil, invalid("持久化挂载必须提供受支持的 fstype，请在 ext4 / xfs / btrfs 中选择；实际传入：" + fstype)
		}
		if options == "" {
			options = "defaults"
		}
		if !validFstabOptions(options) {
			return nil, invalid("挂载选项不在允许集内，请只使用 defaults/atime 等受支持项（允许：defaults,noatime,nodiratime,ro,rw,nosuid,nodev,noexec,_netdev,nofail）；实际传入：" + options)
		}
	}
	if perr := r.writeBlocked("sysconfig.disk.mount"); perr != nil {
		return nil, perr
	}
	output, perr := r.execRoot("mount-device", []string{device, mountPoint})
	if perr != nil {
		return nil, perr
	}
	if !r.mountActive(mountPoint) {
		return nil, notApplied("mount 返回成功但 " + mountPoint + " 未出现在 /proc/self/mountinfo")
	}
	persisted := "false"
	if persist {
		line := device + " " + mountPoint + " " + fstype + " " + options + " 0 2"
		persisted, perr = r.persistFstab(device, mountPoint, line, false)
		if perr != nil {
			return nil, perr
		}
	}
	return r.receipt("sysconfig.disk.mount",
		map[string]string{"device": device, "mount_point": mountPoint, "mounted": "true", "persist": persisted}, output)
}

// callDiskUmount 处理 disk.umount。
func (r *Runtime) callDiskUmount(params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	// 零参数（小白直接点按钮）先判通道：让用户看到「为什么不可用」而非「参数不对」（G-33 A1）。
	if emptyParams(params) {
		return nil, r.zeroParamBlocked("sysconfig.disk.umount")
	}
	fields, perr := decodeObject(params)
	if perr != nil {
		return nil, perr
	}
	mountPoint, perr := paramString(fields, "mount_point")
	if perr != nil {
		return nil, perr
	}
	// 顺序有意为之，三层从「用户正在做什么」到「路径形状」逐层收紧：
	//   1. 空值 → 直说缺字段（否则空串会被当成 "/" 报成「不能卸载根」，误导）；
	//   2. 关键挂载点 → 用**卸载语境**的文案（validateMountPoint 里那句是挂载文案，
	//      对 umount("/") 会答非所问）；
	//   3. 通用路径形状（绝对路径 / 无 .. / 无控制字符）。
	if mountPoint == "" {
		return nil, invalid("挂载点不能为空，请先从挂载列表中选择要卸载的挂载点")
	}
	if reason := validateNotCriticalMount(mountPoint); reason != "" {
		return nil, invalid(reason)
	}
	if reason := validateMountPoint(mountPoint); reason != "" {
		return nil, invalid(reason)
	}
	persist, perr := paramBool(fields, "persist")
	if perr != nil {
		return nil, perr
	}
	if perr := r.writeBlocked("sysconfig.disk.umount"); perr != nil {
		return nil, perr
	}
	output, perr := r.execRoot("umount-path", []string{mountPoint})
	if perr != nil {
		return nil, perr
	}
	if r.mountActive(mountPoint) {
		return nil, notApplied("umount 返回成功但 " + mountPoint + " 仍在 /proc/self/mountinfo")
	}
	persisted := "false"
	if persist {
		persisted, perr = r.persistFstab("", mountPoint, "", true)
		if perr != nil {
			return nil, perr
		}
	}
	return r.receipt("sysconfig.disk.umount",
		map[string]string{"mount_point": mountPoint, "mounted": "false", "persist": persisted}, output)
}

// zeroParamBlocked 是零参数写请求的统一答复，**与 uid 无关**（G-33 A1）。
//
// 为什么不能只依赖 writeBlocked：writeBlocked 的第三层闸门是
// 「!isRoot && RootAction==nil」，而 kore 服务本身以 root 运行——root 下这层
// 不拦，零参数就会落到 validate* 的「不能为空」而返回 E_INVALID，让用户点按钮
// 只看到「参数错」，既不知道功能能不能用也不知道下一步做什么。
//
// 这里先把「没填参数」当成能力类答复：闸门若已判定不可用，沿用它的精确原因
// （缺形状/未接线/缺 root）；闸门放行（root 且有通道）也回一条带下一步的
// E_UNSUPPORTED，绝不降级成 E_INVALID。有参数的请求完全不走这里，仍保持
// 真实的「参数校验 → 通道闸门 → 执行」顺序与权限校验。
func (r *Runtime) zeroParamBlocked(method string) *pluginapi.Error {
	if perr := r.writeBlocked(method); perr != nil {
		return perr
	}
	return unsupported(method + " 当前不可用：请求未携带参数，无法确定要修改的对象。" +
		"请先在页面填写必填项（如主机名、时区、条目列表）后重试；" +
		"若填写后仍提示不可用，说明宿主受控写通道尚未接线，请升级 kore 内核与插件到支持版本")
}

// emptyParams 报告 params 是否为「完全空」（null / 缺省 / 空对象）。
//
// 零参数是小白点按钮的典型场景：此时应先判写通道（E_UNSUPPORTED），
// 而不是抛参数错误（E_INVALID）让用户去猜一个填不对的表单（G-33 A1）。
// 有参数（哪怕非法）仍走正常「先校验参数、再判通道」的顺序，保证注入面被拦。
func emptyParams(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return true
	}
	trimmed := strings.TrimSpace(string(raw))
	return trimmed == "null" || trimmed == "{}"
}

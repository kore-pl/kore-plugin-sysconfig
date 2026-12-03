package sysconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRootAction 用临时树模拟内核受控写：
//   - hosts-block-write / fstab-block-write：按块语义替换本插件标记块；
//   - sysctl-dropin-write：把正文写到 etc/sysctl.d/<args[0]>。
func fakeRootAction(t *testing.T, root string) RootActionFunc {
	t.Helper()
	return func(actionID string, args []string, content string) ([]byte, int, error) {
		switch actionID {
		case "hosts-block-write", "fstab-block-write":
			relative := "etc/hosts"
			if actionID == "fstab-block-write" {
				relative = "etc/fstab"
			}
			writeFakeBlock(t, filepath.Join(root, relative), "sysconfig", content)
		case "sysctl-dropin-write":
			if len(args) != 1 {
				t.Fatalf("%s 需要 1 个文件名参数，实际 %d", actionID, len(args))
			}
			path := filepath.Join(root, "etc/sysctl.d", args[0])
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("建目录失败：%v", err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatalf("写 drop-in 失败：%v", err)
			}
		default:
			t.Fatalf("未预期的 root_action：%s", actionID)
		}
		return []byte("ok"), 0, nil
	}
}

// writeFakeBlock 模拟内核块写：替换/追加本插件标记块，其余字节保留。
func writeFakeBlock(t *testing.T, path, pluginID, content string) {
	t.Helper()
	existing := ""
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	}
	_, found := extractBlock(existing, pluginID)
	begin, end := blockBegin(pluginID), blockEnd(pluginID)
	block := begin + "\n" + strings.TrimRight(content, "\n") + "\n" + end + "\n"
	var out string
	if found {
		lines := strings.Split(existing, "\n")
		start, stop := -1, -1
		for index, raw := range lines {
			trimmed := strings.TrimSpace(raw)
			if trimmed == begin {
				start = index
			}
			if trimmed == end && start >= 0 {
				stop = index
				break
			}
		}
		out = strings.Join(lines[:start], "\n") + "\n" + block + strings.Join(lines[stop+1:], "\n")
	} else {
		out = existing
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		out += block
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败：%v", err)
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatalf("写 %s 失败：%v", path, err)
	}
}

// newBlockTestRuntime 构造带 fake 通道的 Runtime（Root 指向临时树）。
func newBlockTestRuntime(t *testing.T, extra map[string]string) *Runtime {
	t.Helper()
	files := map[string]string{
		"etc/hosts": "127.0.0.1 localhost\n",
		"etc/fstab": "UUID=root / ext4 defaults 0 1\n",
	}
	for key, value := range extra {
		files[key] = value
	}
	root := writeTree(t, files)
	return NewRuntime(Options{
		Root:       root,
		StateDir:   root + "data",
		PluginID:   "sysconfig",
		Version:    "0.1.0",
		RootUser:   boolPtr(false),
		RootAction: fakeRootAction(t, root),
	})
}

// TestHostsSetWritesControlledBlock 覆盖 hosts 写：替换块、保留块外内容、回读校验。
func TestHostsSetWritesControlledBlock(t *testing.T) {
	rt := newBlockTestRuntime(t, nil)
	if perr := callJSON(rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"10.0.0.1","hostnames":["web1","db1"]}]}`, nil); perr != nil {
		t.Fatalf("hosts.set 失败：%v", perr)
	}
	content, err := os.ReadFile(rt.opts.Root + "etc/hosts")
	if err != nil {
		t.Fatalf("读取 hosts 失败：%v", err)
	}
	if !strings.Contains(string(content), "127.0.0.1 localhost") {
		t.Fatalf("块外内容被破坏：%q", content)
	}
	body, found := extractBlock(string(content), "sysconfig")
	if !found || len(body) != 1 || strings.TrimSpace(body[0]) != "10.0.0.1 web1 db1" {
		t.Fatalf("受控块内容不符：found=%v body=%q", found, body)
	}
}

// TestHostsSetRejectsInlineComment 覆盖块体不允许行内注释（内核策略）。
func TestHostsSetRejectsInlineComment(t *testing.T) {
	rt := newBlockTestRuntime(t, nil)
	perr := callJSON(rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"10.0.0.1","hostnames":["web1"],"comment":"note"}]}`, nil)
	if perr == nil || !strings.Contains(perr.Message, "行内注释") {
		t.Fatalf("应拒绝行内注释，实际 %v", perr)
	}
}

// TestSysctlPersistWritesDropins 覆盖 sysctl 持久化：每键一个独立 drop-in 并回读。
func TestSysctlPersistWritesDropins(t *testing.T) {
	rt := newBlockTestRuntime(t, nil)
	if perr := callJSON(rt, "sysconfig.sysctl.persist",
		`{"items":[{"key":"net.ipv4.tcp_fin_timeout","value":"30"},{"key":"vm.swappiness","value":"10"}]}`,
		nil); perr != nil {
		t.Fatalf("sysctl.persist 失败：%v", perr)
	}
	dir := rt.opts.Root + "etc/sysctl.d/"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取 sysctl.d 失败：%v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("应有 2 个 drop-in，实际 %d", len(entries))
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "kore-sysconfig-") || !strings.HasSuffix(entry.Name(), ".conf") {
			t.Fatalf("drop-in 命名不符合 kore-<plugin>-*.conf：%s", entry.Name())
		}
	}
	data, _ := os.ReadFile(dir + "kore-sysconfig-net.ipv4.tcp_fin_timeout.conf")
	if !strings.Contains(string(data), "net.ipv4.tcp_fin_timeout = 30") {
		t.Fatalf("drop-in 内容不符：%q", data)
	}
}

// TestPersistFstabUpsertAndRemove 覆盖 fstab 块内记录的增删与幂等。
func TestPersistFstabUpsertAndRemove(t *testing.T) {
	rt := newBlockTestRuntime(t, nil)
	line := "/dev/sdb1 /data ext4 defaults 0 2"
	if state, perr := rt.persistFstab("/dev/sdb1", "/data", line, false); perr != nil || state != "true" {
		t.Fatalf("fstab 追加失败：state=%q err=%v", state, perr)
	}
	// 重复追加必须幂等：同一 device/mountpoint 只保留一条。
	if _, perr := rt.persistFstab("/dev/sdb1", "/data", line, false); perr != nil {
		t.Fatalf("fstab 重复追加失败：%v", perr)
	}
	body, found := extractBlock(rt.readHostFile("etc/fstab"), "sysconfig")
	if !found || len(body) != 1 {
		t.Fatalf("fstab 受控块应只有一条记录：found=%v body=%q", found, body)
	}
	// 删除最后一条时内核不接受空块体，插件应如实返回 skipped_empty 而不是报错。
	state, perr := rt.persistFstab("/dev/sdb1", "/data", "", true)
	if perr != nil {
		t.Fatalf("fstab 删除失败：%v", perr)
	}
	if state != "skipped_empty" {
		t.Fatalf("删除最后一条应 skipped_empty，实际 %q", state)
	}
}

// TestFstabOptionAndTypeAllowlist 锁定插件侧与内核一致的 fstype/options 白名单。
func TestFstabOptionAndTypeAllowlist(t *testing.T) {
	if !validFstabFS("ext4") || !validFstabFS("xfs") || validFstabFS("ntfs") {
		t.Fatal("fstype 白名单判断错误")
	}
	if !validFstabOptions("defaults,noatime") || validFstabOptions("defaults,exec") {
		t.Fatal("options 白名单判断错误")
	}
}

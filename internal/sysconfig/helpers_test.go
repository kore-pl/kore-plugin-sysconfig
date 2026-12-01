package sysconfig

import (
	"os"
	"path/filepath"
	"testing"
)

// writeTree 在临时根下按 map[相对路径]内容 建目录与文件；返回根路径（带尾斜杠）。
//
// 路径中若含 "/" 会自动建父目录，值以 "LINK:" 开头时建软链（目标为后续内容）。
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("建目录 %s: %v", filepath.Dir(full), err)
		}
		if len(content) > 5 && content[:5] == "LINK:" {
			if err := os.Symlink(content[5:], full); err != nil {
				t.Fatalf("建软链 %s: %v", full, err)
			}
			continue
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("写文件 %s: %v", full, err)
		}
	}
	return root + "/"
}

// fixtureProc 是一套最小可用的 /proc 夹具（真实内核格式的裁剪版）。
func fixtureProc() map[string]string {
	return map[string]string{
		"proc/sys/kernel/hostname":  "kore-test\n",
		"proc/sys/kernel/osrelease": "6.8.0-45-generic\n",
		"proc/uptime":               "12345.67 98765.43\n",
		"proc/loadavg":              "0.52 0.58 0.59 1/1234 56789\n",
		"proc/meminfo": "MemTotal:       16384000 kB\n" +
			"MemFree:         2048000 kB\n" +
			"MemAvailable:    8192000 kB\n" +
			"Buffers:          512000 kB\n" +
			"Cached:          4096000 kB\n" +
			"SwapTotal:       2048000 kB\n" +
			"SwapFree:        1024000 kB\n",
		"proc/swaps": "Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n" +
			"/swapfile                               file\t\t2097148\t\t1048572\t\t-2\n",
		"proc/cpuinfo": "processor\t: 0\n" +
			"model name\t: Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz\n" +
			"physical id\t: 0\n" +
			"core id\t\t: 0\n" +
			"cpu MHz\t\t: 2400.000\n" +
			"\n" +
			"processor\t: 1\n" +
			"model name\t: Intel(R) Xeon(R) CPU E5-2680 v4 @ 2.40GHz\n" +
			"physical id\t: 0\n" +
			"core id\t\t: 1\n" +
			"cpu MHz\t\t: 2399.000\n" +
			"\n",
		"proc/mounts": "/dev/sda1 / ext4 rw,relatime 0 0\n" +
			"proc /proc proc rw,nosuid,nodev,noexec,relatime 0 0\n" +
			"sysfs /sys sysfs rw,nosuid,nodev,noexec,relatime 0 0\n" +
			"/dev/sdb1 /mnt/data ext4 rw,relatime 0 0\n",
		"proc/partitions": "major minor  #blocks  name\n" +
			"   8        0  488386584 sda\n" +
			"   8        1  488385536 sda1\n" +
			"   8       16  976630496 sdb\n" +
			"   8       17  976630464 sdb1\n" +
			"   8       32  500000000 sdc\n" +
			" 259        0 1000000000 nvme0n1\n" +
			" 259        1 1000000000 nvme0n1p1\n",
		"proc/sys/vm/swappiness":                "60\n",
		"proc/sys/net/core/somaxconn":           "4096\n",
		"proc/sys/net/ipv4/tcp_fin_timeout":     "60\n",
		"proc/sys/net/ipv4/ip_forward":          "0\n",
		"proc/sys/vm/overcommit_memory":         "0\n",
		"proc/sys/kernel/pid_max":               "4194304\n",
		"proc/sys/kernel/threads-max":           "126976\n",
		"proc/sys/net/ipv4/ip_local_port_range": "32768\t60999\n",
		"etc/os-release": "PRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n" +
			"NAME=\"Ubuntu\"\n" +
			"VERSION_ID=\"24.04\"\n" +
			"ID=ubuntu\n",
		"etc/hosts": "127.0.0.1\tlocalhost\n" +
			"127.0.1.1\tkore-test\n" +
			"\n" +
			"# The following lines are desirable for IPv6 capable hosts\n" +
			"::1     ip6-localhost ip6-loopback\n" +
			"\n" +
			"# >>> kore-sysconfig >>>\n" +
			"192.168.1.10\tapp.internal app\n" +
			"# <<< kore-sysconfig <<<\n" +
			"10.0.0.5 db.internal  # 数据库\n",
	}
}

// newTestRuntime 用夹具建一个 Runtime（Root 指向临时树）。
func newTestRuntime(t *testing.T, extra map[string]string) *Runtime {
	t.Helper()
	files := fixtureProc()
	for key, value := range extra {
		files[key] = value
	}
	root := writeTree(t, files)
	return NewRuntime(Options{
		Root:     root,
		StateDir: root + "data",
		PluginID: "sysconfig",
		Version:  "0.1.0",
	})
}

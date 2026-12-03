package sysconfig

import (
	"bufio"
	"net"
	"strings"
)

// 本文件解析 /etc/hosts 成结构条目。
//
// 只读：写入需要内核 file_write 受控类别（闸门在 gate.go，当前不可用）。
// 解析器本身仍做完整校验（IP 合法性 / 主机名合法性），因为前端编辑器要用它
// 做实时校验，用户手改时看得见错在哪一行。

// maxHostsRawBytes 是返回给前端的原文上限（超出截断并置 Truncated）。
const maxHostsRawBytes = 256 << 10

// 受控块标记：kore 写入的条目只允许出现在这两个标记之间。
//
// 写入侧使用内核 `block_write` 的标记格式（ADR-0028 §12）；旧格式仍被读取识别，
// 以保证升级前写入的条目在界面上仍显示为「受管条目」，下次写入时由内核块写替换。
const (
	hostsManagedBegin       = "# kore:begin sysconfig"
	hostsManagedEnd         = "# kore:end sysconfig"
	hostsLegacyManagedBegin = "# >>> kore-sysconfig >>>"
	hostsLegacyManagedEnd   = "# <<< kore-sysconfig <<<"
)

// parseHosts 把 /etc/hosts 内容解析为条目列表。
//
// 规则（沿用 hosts(5) 与 glibc 的实际行为）：
//   - 空行与以 # 开头的整行注释跳过；
//   - 每行 = IP + 1..N 个主机名 + 可选行尾注释（# 之后）；
//   - IP 必须是合法 IPv4/IPv6（net.ParseIP），非法行**仍然产出条目**但
//     Hostnames 为空、Comment 里注明非法原因——这样用户能在界面上看到
//     「这一行我读不懂」，而不是条目凭空消失；
//   - 受控块内的条目置 Managed=true。
func parseHosts(content string) ([]HostsEntry, int) {
	entries := make([]HostsEntry, 0, 32)
	managedCount := 0
	inManaged := false

	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == hostsManagedBegin || line == hostsLegacyManagedBegin {
			inManaged = true
			continue
		}
		if line == hostsManagedEnd || line == hostsLegacyManagedEnd {
			inManaged = false
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		body, comment := splitHostsComment(line)
		fields := strings.Fields(body)
		if len(fields) == 0 {
			continue
		}
		entry := HostsEntry{Line: lineNo, IP: fields[0], Comment: comment, Managed: inManaged}
		if net.ParseIP(entry.IP) == nil {
			// 保留原始行，但不当作可用条目：Hostnames 为空 + 注释补充原因。
			entry.IP = fields[0]
			entry.Comment = strings.TrimSpace(comment + " 【无法解析的地址：" + fields[0] + "】")
			entries = append(entries, entry)
			continue
		}
		for _, hostname := range fields[1:] {
			if hostname == "" {
				continue
			}
			entry.Hostnames = append(entry.Hostnames, hostname)
		}
		if entry.Managed {
			managedCount++
		}
		entries = append(entries, entry)
	}
	return entries, managedCount
}

// splitHostsComment 以第一个 # 切出行尾注释（hosts 的行内注释不要求前置空格）。
func splitHostsComment(line string) (body, comment string) {
	if idx := strings.IndexByte(line, '#'); idx >= 0 {
		return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:])
	}
	return line, ""
}

// validateHostname 校验主机名（RFC 1123 单标签或点分 FQDN）。
//
// 规则：总长 ≤253；每段 1–63；段内只允许字母/数字/连字符；段首尾不得是连字符；
// 允许下划线（部分内网习惯，hosts 里常见，内核也接受）；不接受空段与纯数字段
// 以外的怪字符。返回空串表示合法，否则返回一句人话原因。
func validateHostname(hostname string) string {
	if hostname == "" {
		return "主机名不能为空"
	}
	if len(hostname) > 253 {
		return "主机名超过 253 个字符"
	}
	for _, label := range strings.Split(hostname, ".") {
		if label == "" {
			return "主机名不能有空段（如连续的 .）"
		}
		if len(label) > 63 {
			return "主机名每段不能超过 63 个字符"
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "主机名每段不能以连字符开头或结尾"
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
				(c >= '0' && c <= '9') || c == '-' || c == '_'
			if !ok {
				return "主机名只能包含字母、数字、连字符与下划线"
			}
		}
	}
	return ""
}

// validateStaticHostname 是 hostnamectl set-hostname 的额外约束：
// 不接受点（那是 FQDN，要设须用 --static 显式语义），最长 64。
func validateStaticHostname(hostname string) string {
	if reason := validateHostname(hostname); reason != "" {
		return reason
	}
	if len(hostname) > 64 {
		return "静态主机名不能超过 64 个字符"
	}
	if strings.Contains(hostname, ".") {
		return "静态主机名不能含点（要设完整域名请用带点的形式并确认内核支持）"
	}
	if strings.HasPrefix(hostname, "_") || strings.HasSuffix(hostname, "_") {
		return "静态主机名不能以下划线开头或结尾"
	}
	return ""
}

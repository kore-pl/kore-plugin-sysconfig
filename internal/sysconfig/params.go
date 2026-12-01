package sysconfig

import (
	"encoding/json"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件补齐 param 取值的数值 / 对象读取原语，与 methods_write.go 的字符串 / 布尔版同族。

// paramInt64 从 params 里取一个整数；缺失返回 0（由调用方的区间校验兜住）。
func paramInt64(fields map[string]json.RawMessage, key string) (int64, *pluginapi.Error) {
	raw, ok := fields[key]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, invalid("请把该字段写成整数（字段名：" + key + "）")
	}
	return value, nil
}

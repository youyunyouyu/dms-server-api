package device

import (
	"fmt"
	"strings"
	"time"
)

// vendorLayout 厂商返回的本地时间格式（不带时区）。
const vendorLayout = "2006-01-02 15:04:05"

// vendorISOLayout 厂商（.NET System.DateTime）请求/响应使用的无时区 ISO 格式。
const vendorISOLayout = "2006-01-02T15:04:05"

// ParseTime 解析厂商时间并按账号时区（UTC 偏移小时）转成 UTC。
//
// 支持 RFC3339（带时区）、"2006-01-02T15:04:05" 与 "2006-01-02 15:04:05"（后两者声明为调用方时区）。
func ParseTime(raw string, tzHours int) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	loc := time.FixedZone("vendor", tzHours*3600)
	for _, layout := range []string{vendorISOLayout, vendorLayout} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("parse time %q: unsupported layout", raw)
}

// FormatLocal 把 UTC 时间格式化为厂商期望的本地时间字符串。
// 厂商 DateTime 字段只接受 ISO 格式，带空格的格式会被判 1001 参数错误。
func FormatLocal(t time.Time, tzHours int) string {
	return t.In(time.FixedZone("vendor", tzHours*3600)).Format(vendorISOLayout)
}

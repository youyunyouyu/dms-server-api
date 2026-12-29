package device

import (
	"fmt"
	"strings"
	"time"
)

// vendorLayout 厂商返回的本地时间格式（不带时区）。
const vendorLayout = "2006-01-02 15:04:05"

// ParseTime 解析厂商时间并按账号时区（UTC 偏移小时）转成 UTC。
//
// 支持 RFC3339（带时区）与 "2006-01-02 15:04:05"（厂商声明为调用方时区）。
func ParseTime(raw string, tzHours int) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	loc := time.FixedZone("vendor", tzHours*3600)
	t, err := time.ParseInLocation(vendorLayout, raw, loc)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse time %q: %w", raw, err)
	}
	return t.UTC(), nil
}

// FormatLocal 把 UTC 时间格式化为厂商期望的本地时间字符串。
func FormatLocal(t time.Time, tzHours int) string {
	return t.In(time.FixedZone("vendor", tzHours*3600)).Format(vendorLayout)
}

package device

import "testing"

func TestParseTime(t *testing.T) {
	rfc, err := ParseTime("2026-09-21T06:00:00Z", 8)
	if err != nil || rfc.UTC().Hour() != 6 {
		t.Fatalf("rfc3339 parse: %v %v", rfc, err)
	}

	// 厂商时间按账号时区（+8）解释，转 UTC 后应减去 8 小时
	local, err := ParseTime("2026-09-21 14:00:00", 8)
	if err != nil {
		t.Fatalf("local parse: %v", err)
	}
	if local.UTC().Hour() != 6 {
		t.Fatalf("want 06:00 UTC, got %s", local.UTC())
	}

	zero, err := ParseTime("2026-09-21 14:00:00", 0)
	if err != nil || zero.UTC().Hour() != 14 {
		t.Fatalf("tz0 parse: %v %v", zero, err)
	}

	// 厂商 JSON DateTime 无时区 ISO 格式，同样按账号时区解释
	iso, err := ParseTime("2026-09-21T14:00:00", 8)
	if err != nil || iso.UTC().Hour() != 6 {
		t.Fatalf("iso parse: %v %v", iso, err)
	}

	if _, err := ParseTime("", 8); err == nil {
		t.Fatal("empty time must fail")
	}
	if _, err := ParseTime("2026/09/21", 8); err == nil {
		t.Fatal("invalid layout must fail")
	}
}

func TestFormatLocalRoundTrip(t *testing.T) {
	parsed, err := ParseTime("2026-09-21 14:30:00", 8)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := FormatLocal(parsed, 8); got != "2026-09-21T14:30:00" {
		t.Fatalf("want 2026-09-21T14:30:00, got %s", got)
	}
}

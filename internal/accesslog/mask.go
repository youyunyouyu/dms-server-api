package accesslog

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// masked 是敏感字段被替换后的固定值。
const masked = "***"

// redactedBody 用于「无法解析且疑似含敏感内容」的整段兜底。
const redactedBody = "[已脱敏：无法安全解析的内容]"

// sensitiveKeys 需要脱敏的字段名（比较时统一转小写）。
var sensitiveKeys = map[string]struct{}{
	"password":      {},
	"token":         {},
	"access_token":  {},
	"refresh_token": {},
	"secret":        {},
	"client_secret": {},
	"authorization": {},
	"api_key":       {},
	"private_key":   {},
}

func isSensitiveKey(key string) bool {
	_, ok := sensitiveKeys[strings.ToLower(key)]
	return ok
}

// maskBody 按内容类型对请求/响应正文脱敏。
//
// truncated=true 表示正文已被截断，JSON 可能不完整，直接走正则兜底，避免整段丢弃。
func maskBody(body, contentType string, truncated bool) string {
	if body == "" {
		return ""
	}
	ct := strings.ToLower(contentType)

	switch {
	case !truncated && (strings.Contains(ct, "json") || json.Valid([]byte(body))):
		if out, ok := maskJSON(body); ok {
			return out
		}
	case strings.Contains(ct, "x-www-form-urlencoded"):
		if out, ok := maskForm(body); ok {
			return out
		}
	}
	return maskPlain(body)
}

// maskJSON 递归脱敏 JSON 对象中的敏感字段。
func maskJSON(body string) (string, bool) {
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		return "", false
	}
	masked, err := json.Marshal(maskValue(v))
	if err != nil {
		return "", false
	}
	return string(masked), true
}

func maskValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSensitiveKey(k) {
				t[k] = masked
				continue
			}
			t[k] = maskValue(val)
		}
		return t
	case []any:
		for i := range t {
			t[i] = maskValue(t[i])
		}
		return t
	default:
		return v
	}
}

// maskForm 脱敏 application/x-www-form-urlencoded 正文。
func maskForm(body string) (string, bool) {
	values, err := url.ParseQuery(body)
	if err != nil {
		return "", false
	}
	for k := range values {
		if isSensitiveKey(k) {
			values[k] = []string{masked}
		}
	}
	return values.Encode(), true
}

// sensitivePairRe 匹配 key: value / key=value 形式的敏感键值对（含 JSON 引号形式）。
var sensitivePairRe = regexp.MustCompile(`(?i)("?(?:password|token|access_token|refresh_token|secret|client_secret|authorization|api_key|private_key)"?\s*[:=]\s*)("?)([^",;&}\s]*)`)

// maskPlain 对无法结构化解析的文本做正则兜底。
// 兜底后仍出现敏感关键字（说明无法确定值边界）时整段替换，避免原样落库。
func maskPlain(body string) string {
	out := sensitivePairRe.ReplaceAllString(body, "${1}${2}"+masked)
	if out != body {
		return out
	}
	lower := strings.ToLower(body)
	for k := range sensitiveKeys {
		if strings.Contains(lower, k) {
			return redactedBody
		}
	}
	return body
}

// maskURL 脱敏 URL query 中的敏感参数；无敏感参数时原样返回，不改变参数顺序。
func maskURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	query := u.Query()
	changed := false
	for k := range query {
		if isSensitiveKey(k) {
			query[k] = []string{masked}
			changed = true
		}
	}
	if !changed {
		return u.String()
	}
	return u.Path + "?" + encodeQuery(query)
}

// encodeQuery 保持参数名有序，便于日志稳定比较。
func encodeQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		for _, v := range values[k] {
			parts = append(parts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

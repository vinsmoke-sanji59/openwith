package domain

import "strings"

// SensitiveSchemes 是默认拒绝写入的 URL scheme。
// 这些关联一旦被脚本误改，影响面是「整个浏览/邮件/通话体验」，因此必须显式 --force。
var SensitiveSchemes = map[string]bool{
	"http":   true,
	"https":  true,
	"mailto": true,
	"ftp":    true,
	"tel":    true,
	"sms":    true,
}

// IsSensitiveScheme 报告该目标是否为敏感 URL scheme。
func IsSensitiveScheme(t Target) bool {
	if t.Kind != KindURLScheme {
		return false
	}
	return SensitiveSchemes[strings.ToLower(t.Value)]
}

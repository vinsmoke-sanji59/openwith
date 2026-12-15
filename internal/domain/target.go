package domain

import (
	"fmt"
	"strings"
)

// TargetKind 是关联目标的类型。
type TargetKind string

const (
	KindExtension TargetKind = "extension"
	KindUTI       TargetKind = "uti"
	KindURLScheme TargetKind = "url_scheme"
)

// Target 是一个待管理的关联目标。
type Target struct {
	Kind  TargetKind
	Value string
}

func (t Target) String() string { return string(t.Kind) + ":" + t.Value }

func (t Target) Valid() bool {
	if t.Value == "" {
		return false
	}
	switch t.Kind {
	case KindExtension:
		return !strings.HasPrefix(t.Value, ".") && !strings.ContainsAny(t.Value, "/ ")
	case KindUTI:
		return strings.Contains(t.Value, ".")
	case KindURLScheme:
		return !strings.ContainsAny(t.Value, ":/ ")
	default:
		return false
	}
}

func ParseTargetKind(s string) (TargetKind, bool) {
	switch strings.ToLower(s) {
	case "ext", "extension", "file":
		return KindExtension, true
	case "uti", "type":
		return KindUTI, true
	case "scheme", "url", "url_scheme", "urlscheme":
		return KindURLScheme, true
	default:
		return "", false
	}
}

// ParseTargetArg 把用户输入解析成 Target。
// 支持：.md / md / public.json / https:  / https
func ParseTargetArg(s string) (Target, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Target{}, fmt.Errorf("empty target")
	}
	if strings.HasSuffix(s, ":") {
		return Target{Kind: KindURLScheme, Value: strings.TrimSuffix(s, ":")}, nil
	}
	if strings.HasPrefix(s, ".") {
		return Target{Kind: KindExtension, Value: strings.TrimPrefix(s, ".")}, nil
	}
	// 形如 public.json / net.daringfireball.markdown 视为 UTI
	if strings.Contains(s, ".") && !strings.ContainsAny(s, "/ ") {
		return Target{Kind: KindUTI, Value: s}, nil
	}
	return Target{Kind: KindExtension, Value: s}, nil
}

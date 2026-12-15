package platform

import (
	"os"
	"os/exec"
	"strings"
)

// macosVersion 返回 macOS 产品版本（失败返回空串）。
func macosVersion() string {
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// appExists 判断路径上的 .app 是否存在。
func appExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

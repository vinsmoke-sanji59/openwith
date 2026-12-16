package app

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
)

// resolveApp 把用户输入（bundle id 或 .app 路径）解析成 App。
func resolveApp(ctx context.Context, mgr platform.HandlerManager, t domain.Target, input string, force bool) (domain.App, error) {
	bundleID := input
	if strings.HasSuffix(input, ".app") {
		out, err := exec.Command("plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", input+"/Contents/Info.plist").Output()
		if err != nil {
			return domain.App{}, fmt.Errorf("读取 %s 的 bundle id 失败: %w", input, err)
		}
		bundleID = strings.TrimSpace(string(out))
	}
	if bundleID == "" {
		return domain.App{}, fmt.Errorf("无法解析应用标识: %q", input)
	}

	cands, err := mgr.Candidates(ctx, t)
	if err == nil {
		for _, c := range cands {
			if c.BundleID == bundleID {
				return c, nil
			}
		}
	}
	if force {
		return domain.App{BundleID: bundleID}, nil
	}
	return domain.App{}, fmt.Errorf("%s 不在 %s 的候选应用列表中（用 --force 强制）", bundleID, t.String())
}

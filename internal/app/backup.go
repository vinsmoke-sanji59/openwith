package app

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/domain"
	"github.com/vinsmoke-sanji59/openwith/internal/storage"
)

func newBackupCmd(g *globals) *cobra.Command {
	var (
		outPath  string
		only     string
		toStdout bool
	)
	cmd := &cobra.Command{
		Use:   "backup",
		Short: "把当前默认关联备份成快照（供 restore 使用）",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			mgr := g.manager()
			caps, _ := mgr.Capabilities(ctx)
			bs, err := mgr.ListBindings(ctx)
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			snap := &storage.Snapshot{Version: storage.SnapshotVersion, Created: time.Now(), OS: caps.OSVersion}
			seen := map[string]bool{}
			// --only 同时匹配扩展名：ListBindings 的目标是 UTI（如 public.plain-text），
			// 用户输入的大多是扩展名（txt）。
			matches := func(t domain.Target, exts []string) bool {
				if only == "" {
					return true
				}
				if matchOnly(only, t) {
					return true
				}
				for _, e := range exts {
					if matchOnly(only, domain.Target{Kind: domain.KindExtension, Value: e}) {
						return true
					}
				}
				return false
			}
			add := func(t domain.Target, h domain.Handler, readable bool, exts []string) {
				if !matches(t, exts) {
					return
				}
				key := t.String()
				if seen[key] {
					return
				}
				seen[key] = true
				snap.Entries = append(snap.Entries, storage.Entry{
					Target:   key,
					Kind:     string(t.Kind),
					Value:    t.Value,
					Handler:  h.BundleID,
					AppName:  h.AppName,
					AppPath:  h.AppPath,
					Readable: readable,
				})
			}
			for _, b := range bs {
				add(b.Target, domain.Handler{BundleID: b.BundleID, AppName: b.AppName, AppPath: b.AppPath}, true, b.Extensions)
			}
			// 配置里声明但当前没有关联的目标也要记录（handler 为空 => 恢复时提示无法自动恢复）
			if cfg, err := config.Load(g.configFile()); err == nil && cfg.Validate() == nil {
				if targets, err := cfg.Targets(); err == nil {
					for _, t := range targets {
						if seen[t.String()] {
							continue
						}
						h, gerr := mgr.Get(ctx, t)
						add(t, h, gerr == nil, nil)
					}
				}
			}
			if len(snap.Entries) == 0 {
				return Exit(ExitUsage, fmt.Errorf("没有可备份的条目（--only 可能过滤掉了全部）"))
			}
			if toStdout {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(snap)
			}
			path := outPath
			if path == "" {
				path = storage.DefaultPath(snap.Created)
			}
			if err := storage.Save(path, snap); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "已备份 %d 条关联 → %s\n", len(snap.Entries), path)
			return nil
		},
	}
	cmd.Flags().StringVar(&outPath, "out", "", "输出路径（默认 ~/Library/Application Support/openwith/backups/<时间>.json）")
	cmd.Flags().StringVar(&only, "only", "", "只备份匹配的目标（支持 * 通配）")
	cmd.Flags().BoolVar(&toStdout, "stdout", false, "输出到标准输出，不落盘")
	return cmd
}

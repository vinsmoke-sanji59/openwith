package app

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
)

func newExportCmd(g *globals) *cobra.Command {
	var asExtension bool
	cmd := &cobra.Command{
		Use:   "export",
		Short: "把当前关联导出为可直接用于 apply 的配置",
		RunE: func(cmd *cobra.Command, args []string) error {
			bs, err := g.manager().ListBindings(cmd.Context())
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			cfg := &config.Config{Version: config.SupportedVersion, Defaults: config.DefaultsDefault()}
			for _, b := range bs {
				if b.BundleID == "" {
					continue
				}
				e := config.Entry{Type: "uti", Value: b.Value, App: b.BundleID}
				if asExtension && len(b.Extensions) > 0 {
					e = config.Entry{Type: "extension", Value: b.Extensions[0], App: b.BundleID}
				}
				cfg.Handlers = append(cfg.Handlers, e)
			}
			data, err := yaml.Marshal(cfg)
			if err != nil {
				return err
			}
			if _, err := os.Stdout.Write(data); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "# 导出 %d 条关联\n", len(cfg.Handlers))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asExtension, "by-extension", false, "按扩展名导出（默认按 UTI）")
	return cmd
}

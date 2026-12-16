package app

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
)

func newValidateCmd(g *globals) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate [config.yaml]",
		Short: "只校验配置文件，不接触系统",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := g.configFile()
			if len(args) == 1 {
				path = args[0]
			}
			cfg, err := config.Load(path)
			if err != nil {
				return Exit(ExitUsage, err)
			}
			if err := cfg.Validate(); err != nil {
				return Exit(ExitUsage, err)
			}
			fmt.Fprintf(os.Stdout, "配置有效：%s（%d 条）\n", path, len(cfg.Handlers))
			return nil
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "init",
		Short: "写出一份示例配置到默认路径",
		RunE: func(cmd *cobra.Command, args []string) error {
			path := g.configFile()
			if err := config.Write(path, config.Example()); err != nil {
				return err
			}
			fmt.Fprintf(os.Stdout, "已写入示例配置：%s\n", path)
			return nil
		},
	})
	return cmd
}

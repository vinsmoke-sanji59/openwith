package app

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newDoctorCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "检查本机能力（枚举模式、helper、写入是否可用）",
		RunE: func(cmd *cobra.Command, args []string) error {
			caps, err := g.manager().Capabilities(cmd.Context())
			if err != nil {
				return Exit(ExitUnsupported, err)
			}
			fmt.Fprintf(os.Stdout, "macOS 版本        : %s\n", orUnknown(caps.OSVersion))
			fmt.Fprintf(os.Stdout, "枚举模式          : %s\n", caps.EnumerateMode)
			if caps.WriteSupported {
				fmt.Fprintf(os.Stdout, "写入              : 可用（helper: %s）\n", caps.HelperPath)
			} else {
				fmt.Fprintf(os.Stdout, "写入              : 不可用（%s）\n", orUnknown(caps.HelperErr))
			}
			fmt.Fprintf(os.Stdout, "配置文件          : %s\n", g.configFile())
			if _, err := os.Stat(g.configFile()); err != nil {
				fmt.Fprintf(os.Stdout, "                   （尚未创建）\n")
			}
			fmt.Fprintf(os.Stdout, "Role 可写         : %v（macOS 不提供 role 维度写入）\n", caps.RoleWritable)
			if !caps.WriteSupported {
				fmt.Fprintln(os.Stdout, "\n提示：写入需要 helper。请用 `make build` 重新构建（内嵌 helper），或设置 OPENWITH_HELPER 指定外部 OpenWithHelper。")
			}
			return nil
		},
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "(未知)"
	}
	return s
}

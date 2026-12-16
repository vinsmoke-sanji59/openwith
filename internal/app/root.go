package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/vinsmoke-sanji59/openwith/internal/config"
	"github.com/vinsmoke-sanji59/openwith/internal/platform"
	"github.com/vinsmoke-sanji59/openwith/internal/tui"
	"golang.org/x/term"
)

// 退出码（见 SPEC §10）。
const (
	ExitOK          = 0
	ExitPartialFail = 1
	ExitDenied      = 2
	ExitUsage       = 3
	ExitUnsupported = 4
	ExitInterrupted = 130
)

type globals struct {
	configPath string
	jsonOut    bool
	helperPath string
	noWrite    bool
	mgr        platform.HandlerManager
}

func (g *globals) manager() platform.HandlerManager {
	if g.mgr == nil {
		g.mgr = platform.NewManager(platform.Options{HelperPath: g.helperPath, DisableWrite: g.noWrite})
	}
	return g.mgr
}

func (g *globals) configFile() string {
	if g.configPath != "" {
		return g.configPath
	}
	return config.Path()
}

// exitErr 让子命令可以指定退出码。
type exitErr struct {
	code int
	err  error
}

func (e exitErr) Error() string {
	if e.err == nil {
		return fmt.Sprintf("exit %d", e.code)
	}
	return e.err.Error()
}

func (e exitErr) Unwrap() error { return e.err }

// Exit 返回带退出码的错误。
func Exit(code int, err error) error { return exitErr{code: code, err: err} }

func Execute() int {
	// Ctrl-C 取消上下文：已执行的写入保留结果，未执行的标记 skipped。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cmd := newRootCmd()
	err := cmd.ExecuteContext(ctx)
	if err == nil {
		return ExitOK
	}
	var ee exitErr
	if errors.As(err, &ee) {
		if ee.err != nil {
			fmt.Fprintln(os.Stderr, "错误："+ee.err.Error())
		}
		return ee.code
	}
	fmt.Fprintln(os.Stderr, "错误："+err.Error())
	return ExitUsage
}

// isTerminal 判断 stdin/stdout 都是真终端（/dev/null 也是字符设备，不能用 ModeCharDevice）。
func isTerminal(stdin, stdout *os.File) bool {
	return term.IsTerminal(int(stdin.Fd())) && term.IsTerminal(int(stdout.Fd()))
}

func newRootCmd() *cobra.Command {
	g := &globals{}
	root := &cobra.Command{
		Use:           "openwith",
		Short:         "macOS 默认打开方式管理器",
		Long:          "openwith 列出、审计并修改 macOS 文件类型与 URL Scheme 的默认打开方式。",
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isTerminal(os.Stdin, os.Stdout) {
				return cmd.Help()
			}
			return tui.Run(cmd.Context(), g.manager(), g.configFile())
		},
	}
	root.PersistentFlags().StringVarP(&g.configPath, "config", "c", "", "配置文件路径（默认自动查找）")
	root.PersistentFlags().BoolVar(&g.jsonOut, "json", false, "输出 JSON")
	root.PersistentFlags().StringVar(&g.helperPath, "helper", "", "helper 可执行文件路径")
	root.PersistentFlags().BoolVar(&g.noWrite, "read-only", false, "强制只读模式")

	root.AddCommand(
		newDoctorCmd(g),
		newLsCmd(g),
		newWhichCmd(g),
		newCandidatesCmd(g),
		newAuditCmd(g),
		newExportCmd(g),
		newDiffCmd(g),
		newValidateCmd(g),
		newSetCmd(g),
		newApplyCmd(g),
		newBackupCmd(g),
		newRestoreCmd(g),
	)
	return root
}

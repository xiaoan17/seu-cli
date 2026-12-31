package cli

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"runtime"
	"slices"
	"time"

	"github.com/spf13/cobra"
)

//go:embed browser/balances.js
var readBalances string

//go:embed browser/spending.js
var readSpending string

//go:embed browser/repair.js
var openRepair string

type browserReply map[string]json.RawMessage

func (reply browserReply) state() string {
	var state string
	_ = json.Unmarshal(reply["state"], &state)
	return state
}

func (reply browserReply) result(success ...string) result {
	if slices.Contains(success, reply.state()) {
		return result{body: reply}
	}
	return result{body: reply, code: 1}
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode().Perm()&0111 != 0
}

func currentHomeDir() (string, error) {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home, nil
	}
	if account, err := user.Current(); err == nil && account.HomeDir != "" {
		return account.HomeDir, nil
	}
	return "", errors.New("无法确定当前用户主目录。")
}

func addBalance(root *cobra.Command, commands *registry) {
	accounts := []string{"all", "network", "card"}
	cmd := &cobra.Command{
		Use:   "balance [all|network|card]",
		Short: "查询网费和校园卡余额",
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.MaximumNArgs(1)(cmd, args); err != nil {
				return err
			}
			if len(args) == 1 && !slices.Contains(accounts, args[0]) {
				return errors.New("账户选项必须为 all、network 或 card。")
			}
			return nil
		},
	}
	account := positional("account", "账户类型", "?", "all")
	account["choices"] = accounts
	commands.add(root, cmd, "browser_session", "read", func(cmd *cobra.Command, args []string) (result, error) {
		input := browserInput(cmd)
		input["account"] = "all"
		if len(args) == 1 {
			input["account"] = args[0]
		}
		reply, err := callBrowser(cmd.Context(), "balances", input, 90*time.Second)
		if err != nil {
			return result{}, err
		}
		return reply.result("ok"), nil
	}, account)
}

// PageRunner receives only embedded programs chosen by the CLI. No script,
// navigation URL or profile path is accepted from flags or the environment.
type PageRunner func(context.Context, string, map[string]any, time.Duration) map[string]any
type runnerKey struct{}

func WithPageRunner(ctx context.Context, run PageRunner) context.Context {
	return context.WithValue(ctx, runnerKey{}, run)
}

var browserInput = nativeInput

func nativeInput(cmd *cobra.Command) object {
	if interactive, _ := cmd.Flags().GetBool("interactive"); interactive {
		return object{"interactive": true}
	}
	return object{}
}

var callBrowser = runPageCommand

func runPageCommand(ctx context.Context, program string, input object, timeout time.Duration) (browserReply, error) {
	run, ok := ctx.Value(runnerKey{}).(PageRunner)
	if !ok {
		return nil, errors.New("未初始化原生 WebView。")
	}
	data, err := json.Marshal(run(ctx, program, input, timeout))
	if err != nil {
		return nil, err
	}
	var out browserReply
	if json.Unmarshal(data, &out) != nil || out.state() == "" {
		return nil, errors.New("网页返回格式异常。")
	}
	delete(out, "space")
	delete(out, "new_space")
	return out, nil
}

// PageProgram names are fixed at build time and double as navigation policy keys.
var pagePrograms = map[string]string{
	"activities":        readActivities,
	"balances":          readBalances,
	"campus_info":       readCampusInfo,
	"certificate_types": readCertificateTypes,
	"classrooms":        readClassrooms,
	"evaluation":        readEvaluation,
	"finance":           readFinance,
	"library":           readLibrary,
	"portal":            readPortalApps,
	"portal_tasks":      readPortalTasks,
	"recharge":          openRecharge,
	"reimburse":         readReimburse,
	"repair":            openRepair,
	"repair_history":    readRepairHistory,
	"spending":          readSpending,
	"sports":            readSports,
}

func PageProgram(name string) string { return pagePrograms[name] }

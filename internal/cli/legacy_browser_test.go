package cli

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const finishBrowser = `
const task = await taskSpace(input.space);
await task.finish({keep: []});
console.log('SEU_CLI_RESULT {"state":"finished"}');
`

// 脚本拿到任务空间后立刻打印的一行进度：超时被杀时，Go 侧据此知道该收掉哪个空间。
const progressPrefix = "SEU_CLI_PROGRESS "

type sessionFlags struct {
	space  int
	resume bool
}

func (s *sessionFlags) bind(cmd *cobra.Command, label string) {
	cmd.Flags().Var(decimalInt{&s.space}, "space", "已有"+label+"任务空间的编号")
	cmd.Flags().BoolVar(&s.resume, "resume", false, "在用户完成登录后继续此空间")
	preRun := cmd.PreRunE
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		hasSpace := cmd.Flags().Changed("space")
		if s.resume && !hasSpace {
			return errors.New("--resume 需要通过 --space 指定已有任务空间编号。")
		}
		if hasSpace && s.space <= 0 {
			return errors.New("--space 必须是正整数。")
		}
		if preRun != nil {
			return preRun(cmd, args)
		}
		return nil
	}
}

func (s sessionFlags) input(cmd *cobra.Command) object {
	var space any
	if cmd.Flags().Changed("space") {
		space = s.space
	}
	return object{"space": space, "resume": s.resume}
}

// 单点登录时限的覆盖项（毫秒），来自环境变量，供 campus.js 的 input.signon 使用。
// 一个都没设（或都是脏值）时返回 nil：脚本用内置缺省值，传给浏览器的输入也跟以前一样。
func signOnOverrides() object {
	overrides := object{}
	for key, name := range map[string]string{
		"timeout": "SEU_CLI_SIGNON_TIMEOUT",
		"settle":  "SEU_CLI_SIGNON_SETTLE",
		"poll":    "SEU_CLI_SIGNON_POLL",
	} {
		if value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name))); err == nil && value >= 0 {
			overrides[key] = value
		}
	}
	if len(overrides) == 0 {
		return nil
	}
	return overrides
}

// withSignOn 复制一份输入再挂上 signon，不改动调用方手里的 map。
func withSignOn(input object, signOn object) object {
	merged := make(object, len(input)+1)
	for key, value := range input {
		merged[key] = value
	}
	merged["signon"] = signOn
	return merged
}

func browserExecutable() (string, error) {
	if custom := strings.TrimSpace(os.Getenv("SEU_CLI_BROWSER")); custom != "" {
		if isExecutableFile(custom) {
			return custom, nil
		}
		return "", errors.New("SEU_CLI_BROWSER 指定的 ego-browser 不可用。")
	}
	if path, err := exec.LookPath("ego-browser"); err == nil {
		return path, nil
	}
	name := "ego-browser"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	candidates := []string{}
	if home, err := currentHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", name),
			// Ego Lite 用这个目录指向当前版本（Windows 上是目录联接，macOS 上是符号链接），
			// ego-browser 就在里面：PATH 里没带上它时也能找到。
			filepath.Join(home, ".local", "share", "ego", "active_version_dir", name),
		)
	}
	if runtime.GOOS == "windows" {
		if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
			candidates = append(candidates,
				filepath.Join(localAppData, "Programs", "ego-browser", name),
				filepath.Join(localAppData, "ego-browser", name),
			)
		}
		// Ego Lite 的 Windows 安装目录（Application\Current 指向当前版本号目录）。
		if programFiles := strings.TrimSpace(os.Getenv("ProgramFiles")); programFiles != "" {
			candidates = append(candidates,
				filepath.Join(programFiles, "Citro Labs", "ego lite", "Application", "Current", name),
			)
		}
	}
	for _, path := range candidates {
		if isExecutableFile(path) {
			return path, nil
		}
	}
	return "", errors.New("没有找到 ego-browser。")
}

func legacyBrowser(ctx context.Context, script string, input object, timeout time.Duration) (browserReply, error) {
	path, err := browserExecutable()
	if err != nil {
		return nil, err
	}
	if signOn := signOnOverrides(); signOn != nil {
		input = withSignOn(input, signOn)
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "nodejs")
	// 超时要连同 ego-browser 派生的子进程一起结束，否则会留下残余的浏览器进程。
	tree := newProcessTree(cmd)
	cmd.Cancel = func() error { return tree.kill(cmd) }
	cmd.WaitDelay = 2 * time.Second
	cmd.Stdin = io.MultiReader(strings.NewReader("const input = "), bytes.NewReader(encoded), strings.NewReader(";\n"+script))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		tree.release()
		return nil, err
	}
	tree.assign(cmd)
	runErr := cmd.Wait()
	tree.release()
	if ctx.Err() != nil {
		return timeoutReply(timeout, stdout.Bytes(), stderr.Bytes()), nil
	}
	for _, output := range [][]byte{stderr.Bytes(), stdout.Bytes()} {
		if reply := lastBrowserResult(output); reply != nil {
			return reply, nil
		}
	}
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return nil, runErr
	}
	code := 0
	if exit != nil {
		code = exit.ExitCode()
	}
	return browserReply{
		"state":       json.RawMessage(`"browser_error"`),
		"driver_exit": json.RawMessage(strconv.Itoa(code)),
	}, nil
}

func lastBrowserProgress(output []byte) browserReply {
	lines := bytes.Split(output, []byte{'\n'})
	for i := len(lines) - 1; i >= 0; i-- {
		if line, ok := bytes.CutPrefix(lines[i], []byte(progressPrefix)); ok {
			var progress browserReply
			if json.Unmarshal(line, &progress) == nil {
				return progress
			}
		}
	}
	return nil
}

// 超时也要给出 JSON：调用方和 Agent 都要能按 state 判断，而不是拿到一行纯文本错误。
// 只有本次新建的任务空间才会被收掉，用户自己的空间保持原样。
func timeoutReply(timeout time.Duration, outputs ...[]byte) browserReply {
	reply := browserReply{
		"state":      json.RawMessage(`"browser_timeout"`),
		"timeout_ms": json.RawMessage(strconv.FormatInt(timeout.Milliseconds(), 10)),
	}
	for _, output := range outputs {
		progress := lastBrowserProgress(output)
		if progress == nil {
			continue
		}
		space := progress["space"]
		if len(space) == 0 || string(space) == "null" {
			continue
		}
		var newSpace bool
		_ = json.Unmarshal(progress["new_space"], &newSpace)
		if !newSpace {
			reply["space"] = space
			return reply
		}
		// 超时的上下文已经失效，收尾用一个新的上下文。
		cleanup, err := callBrowser(context.Background(), finishBrowser, object{"space": space}, 10*time.Second)
		if err != nil || cleanup.state() != "finished" {
			reply["space"] = space
		}
		return reply
	}
	return reply
}

func lastBrowserResult(output []byte) browserReply {
	lines := bytes.Split(output, []byte{'\n'})
	for i := len(lines) - 1; i >= 0; i-- {
		if line, ok := bytes.CutPrefix(lines[i], []byte("SEU_CLI_RESULT ")); ok {
			var reply browserReply
			if json.Unmarshal(line, &reply) == nil && reply.state() != "" {
				return reply
			}
		}
	}
	return nil
}

func finishLookup(ctx context.Context, reply browserReply) {
	if raw := reply["space"]; len(raw) > 0 && string(raw) != "null" {
		cleanup, err := callBrowser(ctx, finishBrowser, object{"space": raw}, 10*time.Second)
		if err == nil && cleanup.state() == "finished" {
			delete(reply, "space")
		}
	}
}

// Run gives usage errors and business errors distinct exit codes.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return execute(ctx, newRoot(), args, stdout, stderr)
}

func newRoot() *cobra.Command {
	var commands registry
	root := baseRoot(Version, &commands)
	addDoctor(root, &commands)
	addLogin(root, &commands)
	addSession(root, &commands)
	addLogout(root, &commands)
	addServices(root, &commands)
	addCatalog(root, &commands)
	addPortal(root, &commands)
	addAcademic(root, &commands)
	addLibrary(root, &commands)
	addSpending(root, &commands)
	addBalance(root, &commands)
	addRecharge(root, &commands)
	addNetwork(root, &commands)
	addRepair(root, &commands)
	addCampusInfo(root, &commands)
	addFinance(root, &commands)
	addGrades(root, &commands)
	addClassrooms(root, &commands)
	addSports(root, &commands)
	addActivities(root, &commands)
	addEvaluation(root, &commands)
	addNotices(root, &commands)
	addWiki(root, &commands)
	for _, spec := range commands {
		if spec.authentication == "browser_session" && spec.command.Flags().Lookup("space") == nil {
			new(sessionFlags).bind(spec.command, spec.command.Name())
		}
	}
	return root
}

// Keep the former protocol available only to its regression fixtures.
func init() {

	browserInput = func(cmd *cobra.Command) object {
		if cmd.Flags().Lookup("space") == nil {
			return nativeInput(cmd)
		}
		space, _ := strconv.Atoi(cmd.Flags().Lookup("space").Value.String())
		resume, _ := cmd.Flags().GetBool("resume")
		return sessionFlags{space, resume}.input(cmd)
	}
}

//go:embed testdata/v013/campus.js
var campusBrowser string

//go:embed testdata/v013/*.js
var oldEntries embed.FS

func init() {
	programs := map[string]*string{
		"activities":        &readActivities,
		"balances":          &readBalances,
		"campus_info":       &readCampusInfo,
		"certificate_types": &readCertificateTypes,
		"classrooms":        &readClassrooms,
		"evaluation":        &readEvaluation,
		"finance":           &readFinance,
		"library":           &readLibrary,
		"portal":            &readPortalApps,
		"portal_tasks":      &readPortalTasks,
		"recharge":          &openRecharge,
		"reimburse":         &readReimburse,
		"repair":            &openRepair,
		"repair_history":    &readRepairHistory,
		"spending":          &readSpending,
		"sports":            &readSports,
	}
	for name, dest := range programs {
		core, _, _ := strings.Cut(*dest, "// Native entry")
		if name == "portal_tasks" {
			core, _, _ = strings.Cut(core, "async function readApplication(")
		}
		entry, err := oldEntries.ReadFile("testdata/v013/" + name + ".js")
		if err != nil {
			panic(err)
		}
		*dest = core + "\n" + string(entry)
	}
	callBrowser = func(ctx context.Context, script string, input object, timeout time.Duration) (browserReply, error) {
		if ctx.Value(runnerKey{}) != nil {
			return runPageCommand(ctx, script, input, timeout)
		}
		p := programs[script]
		if p == nil {
			return legacyBrowser(ctx, script, input, timeout)
		}
		reply, err := legacyBrowser(ctx, campusBrowser+*p, input, timeout)
		if err != nil {
			return reply, err
		}
		var fresh bool
		_ = json.Unmarshal(reply["new_space"], &fresh)
		delete(reply, "new_space")
		if fresh && finishFixture(script, reply.state(), input) {
			finishLookup(ctx, reply)
		}
		return reply, nil
	}
}

// Old command fixtures model ownership separately from native WebView lifetime.
func finishFixture(name, state string, input object) bool {
	switch name {
	case "repair", "repair_history":
		return false
	case "campus_info":
		return true
	case "certificate_types":
		return state != "login_required" && state != "browser_timeout"
	case "finance":
		return slices.Contains(financeVerifiedStates, state)
	case "reimburse":
		return slices.Contains(reimburseVerifiedStates, state)
	case "classrooms", "sports", "activities", "evaluation":
		return !slices.Contains([]string{"login_required", "login_pending", "resume_required", name + "_space_missing"}, state)
	case "balances":
		return state == "ok" || input["command"] == "alert" && state != "login_required"
	default:
		return state == "ok" || state == "empty"
	}
}

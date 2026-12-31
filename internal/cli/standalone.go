package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/spf13/cobra"
)

// NativeOperation runs a fixed command in the native process.
type NativeOperation func(context.Context, string) map[string]any

// RunStandalone registers the public CLI and its machine-readable schema.
func RunStandalone(ctx context.Context, version string, invoke NativeOperation, args []string, stdout, stderr io.Writer) int {
	var commands registry
	root := baseRoot(version, &commands)
	root.Short = "东南大学校园服务 · 原生 CLI"
	addNotices(root, &commands)
	addServices(root, &commands)
	addCatalog(root, &commands)
	addPortal(root, &commands)
	addLibrary(root, &commands)
	addSpending(root, &commands)
	addRecharge(root, &commands)
	addRepair(root, &commands)
	addCampusInfo(root, &commands)
	addFinance(root, &commands)
	addClassrooms(root, &commands)
	addSports(root, &commands)
	addActivities(root, &commands)
	addEvaluation(root, &commands)
	academic := &cobra.Command{Use: "academic", Short: "教务服务", Args: cobra.NoArgs, RunE: requireCommand}
	root.AddCommand(academic)
	addCertificateTypes(academic, &commands)
	addGraduationGuides(academic, &commands)
	addAcademicLectures(academic, &commands)
	network := addNetworkGroup(root, &commands)
	run := func(action string) operation {
		return func(cmd *cobra.Command, _ []string) (result, error) {
			body := invoke(cmd.Context(), action)
			code := 1
			if body["state"] == "ok" {
				code = 0
			}
			return result{body: body, code: code}, nil
		}
	}
	for _, item := range []struct{ name, desc, auth, effect string }{
		{"doctor", "检测原生 WebView 运行时和桌面环境", "none", "read"},
		{"login", "优先复用已验证的会话，需要认证时默认沿用本机专用 WebView", "none", "start_browser_session"},
		{"session", "在线验证指定服务的本机会话", "native_session", "read"},
		{"logout", "删除指定服务的本地会话，默认保留专用 WebView 中的登录状态和设备标记", "none", "end_browser_session"},
	} {
		cmd := &cobra.Command{Use: item.name, Short: item.desc, Args: cobra.NoArgs}
		if item.name == "doctor" {
			var probe bool
			cmd.Flags().BoolVar(&probe, "probe", false, "在离线窗口验证渲染，并在独立的系统凭据库条目写入、读取、删除随机测试值")
			commands.add(root, cmd, item.auth, item.effect, func(cmd *cobra.Command, args []string) (result, error) {
				if probe {
					return run("doctor.probe")(cmd, args)
				}
				return run("doctor")(cmd, args)
			})
			continue
		}
		var service string
		var profile, temporary, silent bool
		help := "selfservice（校园网自助）或 ehall（研究生教务）"
		if item.name == "login" {
			help += "，all 分别验证两站，只登录失效或缺少会话的服务"
			cmd.Flags().BoolVar(&profile, "remember-device", true, "认证窗口可保留统一认证登录状态与设备标记，设为 false 使用临时窗口")
			cmd.Flags().BoolVar(&temporary, "temporary", false, "需要认证时使用临时窗口，仍会复用和加密保存业务会话")
			cmd.MarkFlagsMutuallyExclusive("remember-device", "temporary")
			cmd.Flags().BoolVar(&silent, "silent", false, "只验证已有会话或尝试本机单点登录，不显示认证窗口。macOS 需要钥匙串授权时直接返回状态")
			cmd.MarkFlagsMutuallyExclusive("temporary", "silent")
		} else if item.name == "logout" {
			cmd.Flags().BoolVar(&profile, "forget-device", false, "同时清空 CLI 专用 WebView 的所有站点数据（影响所有网页服务）")
		}
		cmd.Flags().StringVar(&service, "service", "selfservice", help)
		cmd.PreRunE = func(*cobra.Command, []string) error {
			if service == "selfservice" || service == "ehall" || (service == "all" && item.name == "login") {
				return nil
			}
			return errors.New("--service 应为 " + help)
		}
		commands.add(root, cmd, item.auth, item.effect, func(cmd *cobra.Command, args []string) (result, error) {
			if silent {
				cmd.SetContext(context.WithValue(cmd.Context(), silentLoginKey{}, true))
			}
			action := item.name
			if service != "selfservice" {
				action = service + "." + action
			}
			if profile && !temporary {
				action = "profile." + action
			}
			return run(action)(cmd, args)
		})
	}
	for _, a := range []struct{ name, help string }{
		{"timetable", "查询研究生课表"}, {"exams", "查询研究生当前学期考试安排"}, {"grades", "查询研究生成绩和学分"},
	} {
		group := academic
		if a.name == "grades" {
			group = root
		}
		commands.add(group, &cobra.Command{Use: a.name, Short: a.help, Args: cobra.NoArgs}, "native_session", "read", run("ehall."+a.name))
	}
	for _, report := range networkReports {
		commands.add(network, &cobra.Command{Use: report.name, Short: report.short, Args: cobra.NoArgs}, "native_session", "read", run(report.name))
	}
	addBalance(root, &commands)
	for i := range commands {
		if commands[i].authentication == "browser_session" {
			commands[i].authentication = "native_webview"
			c := commands[i].command
			if c.Name() == "certificate-types" {
				commands[i].authentication = "native_session"
			} else {
				c.Flags().Bool("interactive", false, "仅在需要统一认证时显示本机专用登录窗口")
			}
		}
	}
	return execute(ctx, root, args, stdout, stderr)
}

// AcademicURL only returns fixed, reviewed eHall entry points.
func AcademicURL(action string) string {
	switch action {
	case "timetable":
		return academicTimetableEntry
	case "exams":
		return academicExamsEntry
	case "grades":
		return gradesEntry
	}
	return ""
}

// NativeAcademicReport applies the same strict field checks as the legacy
// readers. Never surface browser metadata or a URL supplied by the page.
func NativeAcademicReport(action, raw string) map[string]any {
	bad := map[string]any{"state": "structure_mismatch"}
	var reply browserReply
	if json.Unmarshal([]byte(raw), &reply) != nil || reply.state() != "ok" || reply["space"] != nil || reply["entry"] != nil {
		return bad
	}
	reply["entry"], _ = json.Marshal(AcademicURL(action))
	switch action {
	case "timetable":
		r, err := decodeAcademicTimetable(reply)
		if err == nil {
			return map[string]any{"state": "ok", "entry": r.Entry, "scope": r.Scope, "headers": r.Headers, "empty": r.Empty, "courses": r.Courses, "count": len(r.Courses)}
		}
	case "exams":
		r, err := decodeAcademicExams(reply)
		if err == nil {
			return map[string]any{"state": "ok", "entry": r.Entry, "scope": r.Scope, "term": r.Term, "empty": r.Empty, "exams": r.Exams, "count": len(r.Exams)}
		}
	case "grades":
		r, err := decodeGrades(reply)
		if err == nil {
			return gradeReport(r, reply).body.(object)
		}
	}
	return bad
}

type silentLoginKey struct{}

func SilentLogin(ctx context.Context) bool { return ctx.Value(silentLoginKey{}) == true }

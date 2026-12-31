package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var portalApplicationStatuses = []string{
	"已完成", "办理中", "审批中", "处理中", "进行中", "待办理", "已办结", "已撤销", "已终止", "已退回",
}

const portalApplicationScope = "first_visible_page"

// 本命令会输出的全部字段；页面读到的其它内容一律不带出。
var portalApplicationKeys = []string{
	"state", "name", "source", "status", "scope", "count", "matches", "provider", "space",
}

func portalApplicationLabel(value, label string) (string, error) {
	if strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", fmt.Errorf("%s不能包含换行、制表符或控制字符。", label)
	}
	// 与页面上的规范化一致：合并空白并去掉首尾空白。
	normalized := strings.Join(strings.Fields(value), " ")
	if normalized == "" {
		return "", fmt.Errorf("%s不能为空。", label)
	}
	return normalized, nil
}

func portalApplicationQuery(name, source string) (string, string, error) {
	wantedName, err := portalApplicationLabel(name, "事项名称")
	if err != nil {
		return "", "", err
	}
	wantedSource, err := portalApplicationLabel(source, "服务来源")
	if err != nil {
		return "", "", err
	}
	return wantedName, wantedSource, nil
}

func addPortalApplication(group *cobra.Command, commands *registry) {
	cmd := &cobra.Command{
		Use:   "application NAME",
		Short: "只读查询个人中心我的申请中指定事项的办理状态",
		Args:  cobra.ExactArgs(1),
	}
	var source string
	cmd.Flags().StringVar(&source, "source", "", "服务来源名称，需与申请卡片显示的名称一致")
	_ = cmd.MarkFlagRequired("source")
	// 名称与来源属于用法错误，在启动浏览器前就拒绝。
	cmd.PreRunE = func(_ *cobra.Command, args []string) error {
		_, _, err := portalApplicationQuery(args[0], source)
		return err
	}
	commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, args []string) (result, error) {
		name, wantedSource, err := portalApplicationQuery(args[0], source)
		if err != nil {
			return result{}, err
		}
		input := browserInput(cmd)
		// 入口标记只在共用脚本里选择「申请状态」入口，不携带任何地址。
		input["entry"] = "application"
		input["name"], input["source"] = name, wantedSource
		reply, err := callBrowser(cmd.Context(), "portal_tasks", input, 120*time.Second)
		if err != nil {
			return result{}, err
		}
		unknown := unknownPortalApplicationKeys(reply)
		switch reply.state() {
		case "ok", "empty":
			// 成功结果必须干净：多出任何字段都说明页面内容被带了出来。
			if len(unknown) > 0 {
				return result{}, portalApplicationUnverifiable
			}
			if err := verifyPortalApplication(reply, name, wantedSource); err != nil {
				return result{}, err
			}
			return result{body: portalApplicationReport(reply, name, wantedSource)}, nil
		}
		// 失败状态只放行已知字段，页面上读到的其它内容一律不带出。
		for _, key := range unknown {
			delete(reply, key)
		}
		return reply.result("ok", "empty"), nil
	}, positional("name", "申请事项名称，需与申请卡片显示的名称一致", "1", ""))
}

var portalApplicationUnverifiable = errors.New("个人中心申请状态结果无法核验。")

func unknownPortalApplicationKeys(reply browserReply) []string {
	var unknown []string
	for key := range reply {
		if !slices.Contains(portalApplicationKeys, key) {
			unknown = append(unknown, key)
		}
	}
	return unknown
}

// verifyPortalApplication 只接受本命令自己认得的形状：查询条件回显一致、
// 首屏口径正确、状态是实测过的那一个。空列表必须真的是零条。
func verifyPortalApplication(reply browserReply, name, source string) error {
	if string(reply["scope"]) != `"`+portalApplicationScope+`"` {
		return portalApplicationUnverifiable
	}
	var gotName, gotSource string
	if json.Unmarshal(reply["name"], &gotName) != nil || gotName != name {
		return portalApplicationUnverifiable
	}
	if json.Unmarshal(reply["source"], &gotSource) != nil || gotSource != source {
		return portalApplicationUnverifiable
	}
	if _, present := reply["provider"]; present {
		return portalApplicationUnverifiable
	}
	if reply.state() == "empty" {
		var count int
		if json.Unmarshal(reply["count"], &count) != nil || count != 0 {
			return portalApplicationUnverifiable
		}
		if _, present := reply["status"]; present {
			return portalApplicationUnverifiable
		}
		return nil
	}
	var status string
	if json.Unmarshal(reply["status"], &status) != nil || !slices.Contains(portalApplicationStatuses, status) {
		return portalApplicationUnverifiable
	}
	return nil
}

func portalApplicationReport(reply browserReply, name, source string) object {
	report := object{"state": reply.state(), "name": name, "source": source, "scope": portalApplicationScope}
	if reply.state() == "empty" {
		report["count"] = 0
	} else {
		report["status"] = reply["status"]
	}
	if raw, present := reply["space"]; present {
		report["space"] = raw
	}
	return report
}

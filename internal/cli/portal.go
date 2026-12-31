package cli

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"
)

//go:embed browser/portal.js
var readPortalApps string

const portalService = "信息门户应用中心"
const portalHomeURL = "https://i.seu.edu.cn/"

// 只读取门户当前可见的一批结果，不滚动、不翻页，也不代表全量应用。
const portalScope = "portal_visible_results"

// The portal limits the search input to 100 UTF-16 code units.
const portalKeywordLimit = 100

func portalKeyword(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	keyword := strings.TrimSpace(args[0])
	if keyword == "" {
		return "", errors.New("关键词不能为空。")
	}
	if strings.ContainsAny(keyword, "\n\r\t") {
		return "", errors.New("关键词不能包含换行或制表符。")
	}
	if len(utf16.Encode([]rune(keyword))) > portalKeywordLimit {
		return "", fmt.Errorf("关键词不能超过 %d 个字符。", portalKeywordLimit)
	}
	return keyword, nil
}

func unverifiedPortal(keyword, reason string) result {
	return result{
		body: object{"state": "portal_unverified", "keyword": keyword, "reason": reason},
		code: 1,
	}
}

func addPortal(root *cobra.Command, commands *registry) {
	group := &cobra.Command{
		Use: "portal", Short: portalService, Args: cobra.NoArgs, RunE: requireCommand,
	}
	root.AddCommand(group)

	cmd := &cobra.Command{
		Use:   "apps [keyword]",
		Short: "在门户应用中心按服务名称查询应用",
		Args:  cobra.MaximumNArgs(1),
	}
	// 关键词属于用法错误，在启动浏览器前就拒绝。
	cmd.PreRunE = func(_ *cobra.Command, args []string) error {
		_, err := portalKeyword(args)
		return err
	}
	commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, args []string) (result, error) {
		keyword, err := portalKeyword(args)
		if err != nil {
			return result{}, err
		}
		input := browserInput(cmd)
		input["url"], input["keyword"] = portalHomeURL, keyword
		reply, err := callBrowser(cmd.Context(), "portal", input, 90*time.Second)
		if err != nil {
			return result{}, err
		}
		state := reply.state()
		if state != "ok" && state != "empty" {
			return reply.result("ok", "empty"), nil
		}
		var searched string
		if err := json.Unmarshal(reply["keyword"], &searched); err != nil || searched != keyword {
			return unverifiedPortal(keyword, "页面关键词与查询条件不一致。"), nil
		}
		var services []string
		if err := json.Unmarshal(reply["services"], &services); err != nil || services == nil {
			return unverifiedPortal(keyword, "应用列表结构无法核验。"), nil
		}
		if (state == "empty") != (len(services) == 0) {
			return unverifiedPortal(keyword, "空列表标记与应用数量不一致。"), nil
		}
		report := object{
			"state": state, "keyword": keyword, "count": len(services),
			"scope": portalScope, "services": services,
		}
		var truncated bool
		if json.Unmarshal(reply["truncated"], &truncated) == nil && truncated {
			report["truncated"] = true
		}
		if raw, present := reply["space"]; present {
			report["space"] = raw
		}
		return result{body: report}, nil
	}, positional("keyword", "服务名称关键词，留空则读取当前可见的一批应用", "?", ""))
	addPortalTasks(group, commands)
	addPortalApplication(group, commands)
}

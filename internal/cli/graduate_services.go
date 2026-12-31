package cli

import (
	_ "embed"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"
)

//go:embed browser/certificate_types.js
var readCertificateTypes string

const certificateEntry = "https://ehall.seu.edu.cn/gsapp/sys/wdzmdysqapp/*default/index.do"

func addCertificateTypes(group *cobra.Command, commands *registry) {
	cmd := &cobra.Command{Use: "certificate-types", Short: "查询当前研究生账号可选的证明类型", Args: cobra.NoArgs}
	commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
		reply, err := callBrowser(cmd.Context(), "certificate_types", browserInput(cmd), 75*time.Second)
		if err != nil {
			return result{}, err
		}
		state := reply.state()
		if state == "login_required" || state == "browser_timeout" {
			return reply.result("ok"), nil
		}
		body := object{"state": state, "entry": certificateEntry}
		if state != "ok" {
			if raw, present := reply["reason"]; present {
				body["reason"] = raw
			}
			return result{body: body, code: 1}, nil
		}
		types := certificateTypes(reply["types"])
		if len(types) == 0 {
			body["state"], body["reason"] = "certificate_unverified", "type_options_unverified"
			return result{body: body, code: 1}, nil
		}
		body["scope"], body["types"], body["count"] = "account_certificate_types", types, len(types)
		return result{body: body}, nil
	})
}

func certificateTypes(raw json.RawMessage) []string {
	var types []string
	if json.Unmarshal(raw, &types) != nil || len(types) > 30 {
		return nil
	}
	seen := make(map[string]bool, len(types))
	for _, label := range types {
		if label == "" || strings.TrimSpace(label) != label || len([]rune(label)) > 60 ||
			strings.ContainsFunc(label, unicode.IsControl) || seen[label] {
			return nil
		}
		seen[label] = true
	}
	return types
}

const degreeGuideURL = "https://seugs.seu.edu.cn/2023/0421/c28879a442527/page.htm"
const masterDegreeGuideURL = "https://seugs.seu.edu.cn/2023/0425/c28879a443196/page.htm"
const blindReviewGuideURL = "https://seugs.seu.edu.cn/2025/0624/c28877a534176/page.htm"

func addGraduationGuides(group *cobra.Command, commands *registry) {
	degree := &cobra.Command{Use: "degree-progress", Short: "查看学位和毕业进度的官方入口及学位申请流程", Args: cobra.NoArgs}
	commands.add(group, degree, "none", "read", func(_ *cobra.Command, _ []string) (result, error) {
		return result{body: object{
			"state": "ok", "scope": "official_entry_guide",
			"entry":   "数智东南 → 工作台 → 学位进度查询",
			"queries": []string{"学位申请进度查询", "毕业申请进度查询"},
			"sources": []object{
				{"name": "东南大学博士研究生答辩及学位申请流程", "url": degreeGuideURL},
				{"name": "东南大学硕士学位申请流程", "url": masterDegreeGuideURL},
			},
		}}, nil
	})
	blindReview := &cobra.Command{Use: "blind-review", Short: "查看校盲评阅书的官方查询和领取方式", Args: cobra.NoArgs}
	commands.add(group, blindReview, "none", "read", func(_ *cobra.Command, _ []string) (result, error) {
		return result{body: object{
			"state": "ok", "scope": "official_entry_guide",
			"entry":   "数智东南 → 工作台 → 校盲评阅书",
			"check":   "评审结果全部返回后，可通过数智东南或研究生综合服务系统查看。",
			"collect": "盖章版评阅书可从数智东南下载，或凭一卡通在校内自助打印机打印。",
			"sources": []object{{"name": "研究生院学位办发布的校盲办理说明", "url": blindReviewGuideURL}},
		}}, nil
	})
}

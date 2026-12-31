package cli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

//go:embed browser/portal_tasks.js
var readPortalTasks string

var portalTaskViews = []string{"pending", "applications"}

type portalTaskRecord struct {
	Name    string  `json:"name"`
	Source  string  `json:"source"`
	ApplyAt *string `json:"apply_at"`
}

func addPortalTasks(group *cobra.Command, commands *registry) {
	cmd := &cobra.Command{
		Use:   "tasks",
		Short: "只读查询个人中心我的待办或我的申请的首批可见记录",
		Args:  cobra.NoArgs,
	}
	var view string
	cmd.Flags().StringVar(&view, "view", "pending", "查询视图：pending（我的待办）或 applications（我的申请）")
	cmd.PreRunE = func(cmd *cobra.Command, _ []string) error {
		if !slices.Contains(portalTaskViews, view) {
			return errors.New("--view 必须为 pending 或 applications。")
		}
		return nil
	}
	commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
		input := browserInput(cmd)
		input["view"] = view
		reply, err := callBrowser(cmd.Context(), "portal_tasks", input, 90*time.Second)
		if err != nil {
			return result{}, err
		}
		if reply.state() != "ok" {
			return reply.result("ok"), nil
		}
		records, err := decodePortalTasks(reply, view)
		if err != nil {
			return result{}, err
		}
		report := object{"state": "ok", "view": view, "scope": "first_visible_page", "records": records, "count": len(records)}
		if raw, present := reply["space"]; present {
			report["space"] = raw
		}
		return result{body: report}, nil
	})
}

func decodePortalTasks(reply browserReply, view string) ([]portalTaskRecord, error) {
	unverifiable := errors.New("个人中心待办结果无法核验。")
	if string(reply["view"]) != `"`+view+`"` || string(reply["scope"]) != `"first_visible_page"` {
		return nil, unverifiable
	}
	var records []portalTaskRecord
	decoder := json.NewDecoder(bytes.NewReader(reply["records"]))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&records); err != nil || records == nil {
		return nil, unverifiable
	}
	var count int
	if err := json.Unmarshal(reply["count"], &count); err != nil || count != len(records) {
		return nil, unverifiable
	}
	for _, record := range records {
		if strings.TrimSpace(record.Name) == "" || strings.TrimSpace(record.Source) == "" {
			return nil, unverifiable
		}
	}
	return records, nil
}

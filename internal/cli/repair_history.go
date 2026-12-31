package cli

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"
)

//go:embed browser/repair_history.js
var readRepairHistory string

// 只返回指定的一批可见记录。
const repairHistoryScope = "visible_batch"

var repairHistoryStatuses = []string{"待受理", "办理中", "待评价", "已评价", "已取消"}

var repairHistoryCodePattern = regexp.MustCompile(`^诉求编号：\s*(\S+)$`)

// 现场「反馈日期」的真实格式为 YYYY/MM/DD HH:mm:ss，保留时分秒。
const repairHistoryDateLayout = "2006/01/02 15:04:05"

type repairHistoryRecord struct {
	Code     string            `json:"code"`
	CodeText string            `json:"code_text"`
	Fields   map[string]string `json:"fields"`
}

type repairDetailStep struct {
	Action string `json:"action"`
	Time   string `json:"time"`
}

type repairDetailRecord struct {
	Code     string             `json:"code"`
	Fields   map[string]string  `json:"fields"`
	Progress []repairDetailStep `json:"progress"`
}

func repairHistoryStatus(raw string) (string, error) {
	status := strings.TrimSpace(raw)
	if !slices.Contains(repairHistoryStatuses, status) {
		return "", fmt.Errorf("--status 必须是 %s 之一。", strings.Join(repairHistoryStatuses, "、"))
	}
	return status, nil
}

func repairHistoryPage(raw int) (int, error) {
	if raw < 1 {
		return 0, errors.New("--page 必须是正整数。")
	}
	return raw, nil
}

func repairHistoryCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if code == "" || strings.ContainsFunc(code, unicode.IsSpace) || strings.ContainsFunc(code, unicode.IsControl) {
		return "", errors.New("诉求编号必须是列表中显示的非空编号。")
	}
	return code, nil
}

// bindRepairHistoryPage 让 --page 可省略；默认 1 时不改变 0.4.0 的回执。
func bindRepairHistoryPage(cmd *cobra.Command, page *int) {
	cmd.Flags().Var(decimalInt{page}, "page", "列表页码，从 1 开始，默认 1")
}

// summarizeRepairHistory 只保留能核对的字段：单号、反馈日期、状态，以及非空的服务组和服务分类。
func summarizeRepairHistory(status string, records []repairHistoryRecord) (object, error) {
	seen := map[string]bool{}
	rows := make([]object, 0, len(records))
	for _, record := range records {
		match := repairHistoryCodePattern.FindStringSubmatch(strings.TrimSpace(record.CodeText))
		if match == nil || record.Code == "" || match[1] != record.Code {
			return nil, errors.New("诉求编号无法核验。")
		}
		if seen[record.Code] {
			return nil, errors.New("诉求编号重复，无法核验。")
		}
		seen[record.Code] = true
		date := strings.TrimSpace(record.Fields["反馈日期"])
		parsed, err := time.Parse(repairHistoryDateLayout, date)
		if err != nil || parsed.Format(repairHistoryDateLayout) != date {
			return nil, errors.New("反馈日期无法核验。")
		}
		row := object{"code": record.Code, "status": status, "date": date}
		for _, field := range []struct{ key, label string }{
			{"service_group", "服务组"},
			{"category", "服务分类"},
		} {
			if value := strings.TrimSpace(record.Fields[field.label]); value != "" {
				row[field.key] = value
			}
		}
		rows = append(rows, row)
	}
	return object{
		"status": status, "count": len(rows), "scope": repairHistoryScope, "records": rows,
	}, nil
}

// summarizeRepairDetail 只认详情页回显的六个字段，进度只保留动作与时间。
func summarizeRepairDetail(status, code string, detail repairDetailRecord) (object, error) {
	if detail.Code != code {
		return nil, errors.New("详情编号与查询编号不一致。")
	}
	echoed := strings.TrimSpace(detail.Fields["诉求编号"])
	if echoed != code {
		return nil, errors.New("详情回显的诉求编号无法核验。")
	}
	state := strings.TrimSpace(detail.Fields["状态"])
	if state == "" {
		return nil, errors.New("详情状态无法核验。")
	}
	date := strings.TrimSpace(detail.Fields["反馈日期"])
	parsed, err := time.Parse(repairHistoryDateLayout, date)
	if err != nil || parsed.Format(repairHistoryDateLayout) != date {
		return nil, errors.New("反馈日期无法核验。")
	}
	fields := object{"code": code, "status": state, "date": date}
	for _, field := range []struct{ key, label string }{
		{"type", "诉求类型"},
		{"service_group", "服务组"},
		{"category", "服务分类"},
	} {
		if value := strings.TrimSpace(detail.Fields[field.label]); value != "" {
			fields[field.key] = value
		}
	}
	// 允许真实空进度；只要有条目，动作和时间都必须有内容。
	steps := make([]object, 0, len(detail.Progress))
	for _, step := range detail.Progress {
		action, at := strings.TrimSpace(step.Action), strings.TrimSpace(step.Time)
		if action == "" || at == "" {
			return nil, errors.New("进度条目无法核验。")
		}
		steps = append(steps, object{"action": action, "time": at})
	}
	return object{
		"status": status, "code": code, "fields": fields, "progress": steps,
	}, nil
}

func unverifiedRepairHistory(status, reason string) result {
	return result{
		body: object{"state": "records_unverified", "status": status, "reason": reason},
		code: 1,
	}
}

func unverifiedRepairDetail(status, code, reason string) result {
	return result{
		body: object{"state": "detail_unverified", "status": status, "code": code, "reason": reason},
		code: 1,
	}
}

func addRepairHistory(group *cobra.Command, commands *registry) {
	cmd := &cobra.Command{Use: "history", Short: "查询本人的报修记录", Args: cobra.NoArgs}
	var status string
	page := 1
	cmd.Flags().StringVar(&status, "status", repairHistoryStatuses[0],
		"诉求状态："+strings.Join(repairHistoryStatuses, "、")+"，默认待受理")
	bindRepairHistoryPage(cmd, &page)
	cmd.PreRunE = func(_ *cobra.Command, _ []string) error {
		if _, err := repairHistoryStatus(status); err != nil {
			return err
		}
		_, err := repairHistoryPage(page)
		return err
	}
	commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
		wanted, err := repairHistoryStatus(status)
		if err != nil {
			return result{}, err
		}
		wantPage, err := repairHistoryPage(page)
		if err != nil {
			return result{}, err
		}
		input := browserInput(cmd)
		input["url"], input["status"] = repairPortal, wanted
		// 省略 --page 时不追加 page 键，保持 0.4.0 的 driver 输入回执原样。
		if cmd.Flags().Changed("page") {
			input["page"] = wantPage
		}
		reply, err := callBrowser(cmd.Context(), "repair_history", input, 120*time.Second)
		if err != nil {
			return result{}, err
		}
		state := reply.state()
		if state != "ok" && state != "empty" {
			return reply.result("ok", "empty"), nil
		}
		var selected string
		if err := json.Unmarshal(reply["status"], &selected); err != nil || selected != wanted {
			return unverifiedRepairHistory(wanted, "页面状态与查询条件不一致。"), nil
		}
		var records []repairHistoryRecord
		if err := json.Unmarshal(reply["records"], &records); err != nil || records == nil {
			return unverifiedRepairHistory(wanted, "记录结构无法核验。"), nil
		}
		if (state == "empty") != (len(records) == 0) {
			return unverifiedRepairHistory(wanted, "空列表标记与记录数量不一致。"), nil
		}
		report, err := summarizeRepairHistory(wanted, records)
		if err != nil {
			return unverifiedRepairHistory(wanted, err.Error()), nil
		}
		report["state"], report["service"] = state, repairService
		if cmd.Flags().Changed("page") {
			report["page"] = wantPage
		}
		if raw, present := reply["space"]; present {
			report["space"] = raw
		}
		return result{body: report}, nil
	})
	addRepairDetail(group, commands)
}

func addRepairDetail(group *cobra.Command, commands *registry) {
	cmd := &cobra.Command{Use: "detail CODE", Short: "读取一条报修诉求的详情与进度", Args: cobra.ExactArgs(1)}
	var status string
	page := 1
	cmd.Flags().StringVar(&status, "status", repairHistoryStatuses[0],
		"诉求所在的状态："+strings.Join(repairHistoryStatuses, "、")+"，默认待受理")
	bindRepairHistoryPage(cmd, &page)
	cmd.PreRunE = func(_ *cobra.Command, args []string) error {
		if _, err := repairHistoryStatus(status); err != nil {
			return err
		}
		if _, err := repairHistoryPage(page); err != nil {
			return err
		}
		_, err := repairHistoryCode(args[0])
		return err
	}
	commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, args []string) (result, error) {
		wanted, err := repairHistoryStatus(status)
		if err != nil {
			return result{}, err
		}
		wantPage, err := repairHistoryPage(page)
		if err != nil {
			return result{}, err
		}
		code, err := repairHistoryCode(args[0])
		if err != nil {
			return result{}, err
		}
		input := browserInput(cmd)
		input["url"], input["status"], input["code"], input["page"] = repairPortal, wanted, code, wantPage
		reply, err := callBrowser(cmd.Context(), "repair_history", input, 120*time.Second)
		if err != nil {
			return result{}, err
		}
		if reply.state() != "ok" {
			return reply.result("ok"), nil
		}
		var selected string
		if err := json.Unmarshal(reply["status"], &selected); err != nil || selected != wanted {
			return unverifiedRepairDetail(wanted, code, "页面状态与查询条件不一致。"), nil
		}
		var detail repairDetailRecord
		if err := json.Unmarshal(reply["code"], &detail.Code); err != nil {
			return unverifiedRepairDetail(wanted, code, "详情结构无法核验。"), nil
		}
		if err := json.Unmarshal(reply["fields"], &detail.Fields); err != nil || detail.Fields == nil {
			return unverifiedRepairDetail(wanted, code, "详情结构无法核验。"), nil
		}
		if err := json.Unmarshal(reply["progress"], &detail.Progress); err != nil || detail.Progress == nil {
			return unverifiedRepairDetail(wanted, code, "进度结构无法核验。"), nil
		}
		report, err := summarizeRepairDetail(wanted, code, detail)
		if err != nil {
			return unverifiedRepairDetail(wanted, code, err.Error()), nil
		}
		report["state"], report["service"] = "ok", repairService
		if cmd.Flags().Changed("page") {
			report["page"] = wantPage
		}
		if raw, present := reply["space"]; present {
			report["space"] = raw
		}
		return result{body: report}, nil
	}, positional("code", "诉求编号", "1", ""))
}

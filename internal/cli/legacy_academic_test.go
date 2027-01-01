package cli

import (
	_ "embed"
	"encoding/json"
	"github.com/spf13/cobra"
	"time"
)

//go:embed testdata/v013/academic.js
var academicEgo string

func readAcademicScript() string { return AcademicViewJS + "\n" + academicEgo }

func addAcademic(root *cobra.Command, commands *registry) {
	group := &cobra.Command{
		Use: "academic", Short: "查询研究生教务信息、办事入口和公开讲座",
		Args: cobra.NoArgs, RunE: requireCommand,
	}
	root.AddCommand(group)
	addCertificateTypes(group, commands)
	addGraduationGuides(group, commands)
	addAcademicLectures(group, commands)

	exams := &cobra.Command{
		Use:   "exams",
		Short: "只读查询研究生当前学期的考试安排",
		Args:  cobra.NoArgs,
	}
	commands.add(group, exams, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
		input := browserInput(cmd)
		input["kind"] = "exams"
		reply, err := callBrowser(cmd.Context(), readAcademicScript(), input, 90*time.Second)
		if err != nil {
			return result{}, err
		}
		var newSpace bool
		_ = json.Unmarshal(reply["new_space"], &newSpace)
		delete(reply, "new_space")
		if reply.state() != "ok" {
			return reply.result("ok"), nil
		}
		decoded, err := decodeAcademicExams(reply)
		if err != nil {
			return result{}, err
		}
		// 只在成功且空间是本次新建时收掉；登录待办等状态要把空间留给用户。
		if newSpace {
			finishLookup(cmd.Context(), reply)
		}
		report := object{
			"state": "ok", "entry": academicExamsEntry, "scope": decoded.Scope,
			"term": decoded.Term, "empty": decoded.Empty, "exams": decoded.Exams, "count": len(decoded.Exams),
		}
		if raw, present := reply["space"]; present {
			report["space"] = raw
		}
		return result{body: report}, nil
	})

	timetable := &cobra.Command{
		Use:   "timetable",
		Short: "只读查询研究生当前课表中的课程及上课时间地点",
		Args:  cobra.NoArgs,
	}
	commands.add(group, timetable, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
		input := browserInput(cmd)
		input["kind"] = "timetable"
		reply, err := callBrowser(cmd.Context(), readAcademicScript(), input, 90*time.Second)
		if err != nil {
			return result{}, err
		}
		var newSpace bool
		_ = json.Unmarshal(reply["new_space"], &newSpace)
		delete(reply, "new_space")
		if reply.state() != "ok" {
			return reply.result("ok"), nil
		}
		decoded, err := decodeAcademicTimetable(reply, "")
		if err != nil {
			return result{}, err
		}
		if newSpace {
			finishLookup(cmd.Context(), reply)
		}
		report := object{
			"state": "ok", "entry": academicTimetableEntry, "scope": decoded.Scope,
			"headers": decoded.Headers, "empty": decoded.Empty, "courses": decoded.Courses, "count": len(decoded.Courses),
		}
		if raw, present := reply["space"]; present {
			report["space"] = raw
		}
		return result{body: report}, nil
	})
}

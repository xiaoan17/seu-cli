package cli

import (
	_ "embed"
	"encoding/json"
	"github.com/spf13/cobra"
	"time"
)

//go:embed testdata/v013/grades.js
var gradesEgo string

func readGradesScript() string { return GradesViewJS + "\n" + gradesEgo }

func addGrades(root *cobra.Command, commands *registry) {
	cmd := &cobra.Command{
		Use:   "grades",
		Short: "查询研究生成绩、学分与规格化平均成绩（只读）",
		Args:  cobra.NoArgs,
	}
	commands.add(root, cmd, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
		input := browserInput(cmd)
		reply, err := callBrowser(cmd.Context(), readGradesScript(), input, 90*time.Second)
		if err != nil {
			return result{}, err
		}
		var newSpace bool
		_ = json.Unmarshal(reply["new_space"], &newSpace)
		delete(reply, "new_space")
		if reply.state() != "ok" {
			// 登录、标签页、表结构等状态原样回传；待登录的空间必须留给用户。
			return reply.result("ok"), nil
		}
		decoded, err := decodeGrades(reply)
		if err != nil {
			return unverifiedGrades(err.Error()), nil
		}
		// 只在成功且空间是本次新建时收掉。
		if newSpace {
			finishLookup(cmd.Context(), reply)
		}
		return gradeReport(decoded, reply), nil
	})
}

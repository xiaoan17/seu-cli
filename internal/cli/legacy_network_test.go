package cli

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"github.com/spf13/cobra"
	"time"
)

//go:embed testdata/v013/network_ego.js
var networkEgo string

func readNetwork() string { return NetworkViewJS + "\n" + networkEgo }

func addNetwork(root *cobra.Command, commands *registry) {
	group := addNetworkGroup(root, commands)
	for _, report := range networkReports {
		cmd := &cobra.Command{Use: report.name, Short: report.short, Args: cobra.NoArgs}
		commands.add(group, cmd, "browser_session", "read", func(cmd *cobra.Command, _ []string) (result, error) {
			input := browserInput(cmd)
			input["report"] = report.name
			reply, err := callBrowser(cmd.Context(), readNetwork(), input, 90*time.Second)
			if err != nil {
				return result{}, err
			}
			var newSpace bool
			_ = json.Unmarshal(reply["new_space"], &newSpace)
			delete(reply, "new_space")
			if reply.state() != "ok" {
				return reply.result("ok"), nil
			}
			for _, field := range report.required {
				if len(reply[field]) == 0 {
					return result{}, fmt.Errorf("校园网 %s 结果无法核验。", report.name)
				}
			}
			if newSpace {
				finishLookup(cmd.Context(), reply)
			}
			return reply.result("ok"), nil
		})
	}
}

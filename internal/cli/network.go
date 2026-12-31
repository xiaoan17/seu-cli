package cli

import (
	_ "embed"

	"github.com/spf13/cobra"
)

//go:embed browser/network.js
var NetworkViewJS string

type networkReport struct {
	name     string
	short    string
	required []string
}

var networkReports = []networkReport{
	{"summary", "查询校园网已用流量、账户余额和计费方式", []string{"used_traffic", "balance", "billing_method"}},
	{"bills", "查询校园网月账单的当前显示页", []string{"year", "page", "pagination", "records"}},
	{"topups", "查询校园网充值记录的当前显示页", []string{"range", "page", "pagination", "records"}},
}

func addNetworkGroup(root *cobra.Command, commands *registry) *cobra.Command {
	group := &cobra.Command{
		Use: "network", Short: "管理校园网连接并查询用量、账单和充值记录",
		Args: cobra.NoArgs, RunE: requireCommand,
	}
	root.AddCommand(group)
	group.AddCommand(&cobra.Command{Use: "_service-run", Hidden: true, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error { return runNetworkWorker(cmd.Context()) }})
	addNetworkGateway(group, commands)
	addNetworkService(group, commands)
	return group
}

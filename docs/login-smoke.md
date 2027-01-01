# 原生登录验收

在仓库根目录构建和测试。下列专用窗口测试使用独立的随机存储区。持久化用例适用于 macOS 14 及以上版本。

```sh
go mod verify
go vet ./...
npm test
SEU_TEST_PROFILE=1 go test -run TestNamedProfile -count=1 ./native
SEU_TEST_WEBVIEW=1 go test -count=1 -v ./native
```

1. 真实联调先执行 `session` 和 `session --service ehall`，分开记录状态。不要清理现有数据。
2. 使用 `login --silent` 检查无交互复用。已有会话成功时返回 `reused: true`，不修改加密文件。跨进程和重新构建后复核。
3. 需要时仅对缺失的服务启动一次交互认证，由本人在窗口里处理。认证成功后确认返回 `promotion: kept`，完全退出进程后重跑 `session` 与查询，确认无需再次认证。遇到验证码、VPN、权限拒绝或异常跳转时停止自动重试。检查取消后已有会话仍在。
4. 分别核对网络查询、课表、考试和成绩。对其他站点先运行查询，按需选择支持的 `--interactive`。禁止实际支付、提交报修、操作预约或提交评教。
5. 在隔离测试账号检查临时窗口、普通退出、忘记设备、过期、并发和退出后的静默恢复限制。不要将真实业务回执、Cookie、令牌、账号或认证链接写入测试日志。

实测要点：课表页的行内动作由 jqx 网格处理，原生点击会被网格自己的处理器吞掉，CLI 用 jQuery 触发才能到达应用的委托处理函数；切学期走应用自己的「更改学年学期」对话框（下拉框 widget API + 确定按钮），不读学号、不自行发请求。页面声明「当前选择的学期课表暂未开放查询」时返回 `timetable_term_not_open`（约 2 秒），这不是读取失败；用 `--term` 查其他学期。详情表结构已实测为 `table.zero-grid` + 固定 11 列，`empty: true` 表示页面自己显示「没有数据显示！」。另读 `#wsckbkc-index-table` 里的 `table.mtt_table1`（课程代码、课程名称两列）作为 `pending`；该表不存在即没有未生成课表的课程。`academic exams`、`grades`、`balance`（含校园卡）已实测可用。

## macOS 钥匙串与安装包

运行 `go test -run "TestNoKeychainBackend|TestProfileLockAndLegacyIsolation|TestLogoutExactHost" ./native`，验证登录不再依赖独立密钥、旧文件保持不变、退出不会清理其他主机。

运行 `go test -run TestPromot ./native` 核对保留范围：只保留已审阅域的会话型 Cookie，学校自己带过期时间的 Cookie 不改动，存储区没写回时必须报错。`SEU_TEST_PROFILE=1 go test -run TestNamedProfile ./native` 用随机存储区和虚构域名跨进程验证「会话 Cookie 在退出前被保留、下一进程读得到、清除后确实没有」。

在 macOS 上运行下列命令可重新打包、检查二进制是否包含旧驱动、用临时目录离线安装本机 npm 包并校验文件。不会发布或修改全局安装。

```sh
npm run pack:release
node scripts/check-native.mjs
(cd dist/release && shasum -a 256 -c SHA256SUMS)
```

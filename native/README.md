# seu-cli 2.1 开发版原生 CLI

仓库根目录构建独立的命令行程序，使用 MyGO 的系统 WebView 完成网页认证和只读查询。它不启动 Ego Lite，也不会在失败时切换到外部浏览器。源码与 npm 使用同一构建入口，历史驱动仅用于测试。

## 构建与自检

在仓库根目录执行以下命令。统一使用 Go 1.27.3。本地构建放在 build 目录中，保留 seu-cli 文件名。

```sh
mkdir -p build
CGO_ENABLED=0 go build -o build/seu-cli ./cmd/seu-cli
./build/seu-cli --version
./build/seu-cli doctor
./build/seu-cli schema
```

macOS 使用 WKWebView，专用存储跨进程复用需要 macOS 14 或以上。Windows 需要 WebView2，Linux 需要桌面会话、GTK 4 和 WebKitGTK 6.0。`doctor` 默认检查运行时，`credential_store: not_used` 表示 CLI 不使用系统凭据库。

开发版使用 MyGO 专用 WebView 管理站点数据。CLI 不再访问系统钥匙串。登录成功后，CLI 把这次会话的 Cookie 留在专用 WebView 存储区内 8 小时，只限学校自己的域 `seu.edu.cn` 及其子域（含统一认证发在域上的票据 Cookie），未设置 SameSite 的 Cookie 按 Lax 写回；Cookie 不离开该存储区，也不写入系统凭据库，学校自己带过期时间的 Cookie 不改动。站点把链接或跳转写成明文 http 时，CLI 取消该次导航，只在同一主机上改用 https 重放。旧版加密文件及钥匙串条目保留原样，退出或忘记设备也不会清理它们。升级后若专用窗口没有有效登录态，需要本人重新认证。

`doctor --probe` 在临时窗口加载离线页检查渲染，不访问校园站点或凭据库。

## 校园网自助系统

用下列命令检查校园网登录、跨进程复用和只读查询。

```sh
./build/seu-cli login
./build/seu-cli session
./build/seu-cli network summary
./build/seu-cli balance network
./build/seu-cli network bills
./build/seu-cli network topups
```

## 登录复用和设备验证

- 日常查询先验证目标页面。若明确需要登录，最多尝试一次静默单点登录。网络超时不会触发登录。重复执行 `login` 直接验证成功时返回 `reused: true`。
- 需要认证时，`login`、`login --service ehall` 和 `login --service all` 默认复用同一份 CLI 专用 WebView 数据。新窗口默认隐藏，认证页加载完成后连续停留 3 秒才显示。`--silent` 遇到该情况只返回 `login_required`。以前用过 `--remember-device` 的用户继续沿用原来的存储区。之前临时窗口里丢失的设备标记无法恢复，首次使用专用窗口时学校可能再次验证设备。CLI 不会替用户确认信任设备，也无法保证免除二次验证。
- 持久化期限由学校和 WebView 决定。会话型 Cookie 可能随进程结束而失效。
- `login --temporary` 或 `login --remember-device=false` 仅在本次进程验证登录，不读取或更新持久化窗口，后续查询不会继承临时会话。
- `logout` 只删除指定主机的 Cookie，在配置目录写入空的退出标记，阻止自动登录。显式登录成功后才恢复查询。`logout --forget-device` 还会清除专用 WebView 全部网站数据并标记两站退出。
- 认证窗口只允许预设的 HTTPS 主机。查询按站点校验地址和页面结构，站点数据由 WebView 管理。
- 配置目录 `seu-cli-native` 仅维护进程锁和退出标记。
- session 在线复核指定服务，不输出账户信息。会话被其他进程占用时返回 session_busy。
- 顶层 login 和 network login 的用途不同。后者仍是原有的校园网网关连接和后台重连机制，使用原有独立凭据。请勿把网关登录当成网页认证。
- 原生版还保留公开通知、学位与盲评指引、校园网网关和后台服务管理。以 schema 列出的命令为准。门户、校园卡和财务等业务在专用 WebView 内读取站点数据，按需加 `--interactive`。

## 教务和联合登录

```sh
./build/seu-cli login --service ehall
./build/seu-cli session --service ehall
./build/seu-cli academic timetable
./build/seu-cli academic exams
./build/seu-cli grades
```

也可使用 `login --service all`。两个站点使用同一个 WebView 数据存储区，依次验证各自的页面。两站验证成功不代表账号身份相同。

eHall 的 HTTP 回调会先被取消。只升级通过校验的登录回调或不带查询参数的固定落地页。认证票据不写入诊断。课表和考试均要求同源列表成功响应，单独看到空表或 HTTP 200 不算验证通过。

## 开发验收

```sh
go vet ./... && go test ./... && node scripts/test-bin.mjs
(cd native && go mod verify && go vet ./... && go test -count=1 ./...)
(cd native && SEU_TEST_PROFILE=1 go test -run TestNamedProfile -count=1 -v .)
(cd native && SEU_TEST_WEBVIEW=1 go test -count=1 -v .)
```

最后两条只在有桌面环境时运行。macOS 14 及以上的专用存储测试使用随机命名的测试会话和虚构域名，分五个进程验证 Cookie 和 localStorage 的写入、临时窗口隔离、跨进程读取、清除和确认清空。最后一条用真实的隐藏 WebView 加载合成 HTML 和测试 Cookie，验证默认登录、临时登录、联合登录、会话复用和同一存储区内的查询。测试不连接校园站点，不访问个人钥匙串或正式登录存储区。财务与场馆的测试在离线页面中模拟接口，核对令牌只用于站内请求，返回值不包含令牌或测试账号。真实联调应核对新旧查询的金额、单位、账期和字段，覆盖取消、验证码、受限网络、过期、并发、退出后静默恢复限制和升级后的会话复用。测试记录只保留状态和一致性结论。

升级检查范围和已知限制见 [2.0 升级说明](../docs/releases/v2.0.0.md)。版本号自 2027.1.1 起改用年份加月份加当月序号，最新改动见 [2027.1.1 发版说明](../docs/releases/v2027.1.1.md)。

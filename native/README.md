# seu-cli 1.0 原生 CLI 开发版

下一次正式发布的目标是 v1.0.0。仓库根目录构建独立的命令行程序，使用 MyGO 的系统 WebView 完成网页认证和只读查询。它不启动 Ego Lite，也不会在失败时切换到外部浏览器。源码与 npm 使用同一构建入口，历史驱动仅用于测试。

## 构建与自检

在仓库根目录执行以下命令。统一使用 Go 1.27.3。开发版单独命名，避免覆盖已安装的命令。

```sh
mkdir -p build
CGO_ENABLED=0 go build -o build/seu-cli-v1 ./cmd/seu-cli
./build/seu-cli-v1 --version
./build/seu-cli-v1 doctor
./build/seu-cli-v1 schema
```

macOS 使用 WKWebView，Windows 需要 WebView2，Linux 网页查询需要桌面环境、WebKitGTK 和可用的 Secret Service。doctor 默认只检测 WebView 运行时，Linux 另报显示环境变量是否已配置。credential_store 为 not_probed 表示没有访问凭据库。诊断完成不代表系统已能登录。无桌面环境仍可使用 schema 和公开通知等命令。

macOS 上，日常查询、`session` 和 `login --silent` 会在读取 CLI 业务会话密钥时禁止钥匙串弹窗。若系统要求授权，命令会返回 `keychain_authorization_required`。此时先核对程序来源和路径，再用同一份程序执行相应的 `login`，只在 macOS 系统对话框里授权。临时签名的开发版重新构建后可能再次要求授权。拒绝读取会保留已有的加密会话，无需清除设备或重置校园密码。

默认 `doctor` 不访问凭据库。可选的 `doctor --probe` 会在隔离窗口渲染离线页，并使用独立的随机测试条目验证系统凭据库的写入、读取和删除。系统可能弹出授权提示。诊断不会访问校园站点。

## 校园网自助系统

校园网自助系统和研究生教务 eHall 分开管理会话。在 macOS arm64 上，校园网登录、系统钥匙串读写、新进程会话恢复和下列四项业务查询已通过真实账号测试。教务查询目前通过了合成页面测试，真实联合登录曾在 eHall 回调时被拦截。修正后的回调、教务查询、VPN 跳转、其他平台和正式签名升级仍待实测。

```sh
./build/seu-cli-v1 login
./build/seu-cli-v1 session
./build/seu-cli-v1 network summary
./build/seu-cli-v1 balance network
./build/seu-cli-v1 network bills
./build/seu-cli-v1 network topups
```

## 登录复用和设备验证

- 日常查询直接执行对应命令。查询不会自动打开认证页。重复执行 login 时先在线验证已有会话，验证成功返回 reused，不重新保存或延长有效期。网络超时、钥匙串拒绝访问等情况也不会自动重新登录。
- 需要认证时，`login`、`login --service ehall` 和 `login --service all` 默认复用同一份 CLI 专用 WebView 数据。新窗口默认隐藏，认证页加载完成后连续停留 3 秒才显示。`--silent` 遇到该情况只返回 `login_required`。以前用过 `--remember-device` 的用户继续沿用原来的存储区。之前临时窗口里丢失的设备标记无法恢复，首次使用专用窗口时学校可能再次验证设备。CLI 不会替用户确认信任设备，也无法保证免除二次验证。
- 专用 WebView 可能保留统一认证 Cookie、站点存储和缓存，与 CLI 加密业务会话相互独立。按当前 MyGO 版本的实现，macOS 14 之前的系统无法跨进程保存专用窗口数据。
- `login --temporary` 或 `login --remember-device=false` 仅让认证窗口临时运行，两种写法任选其一。临时窗口不读取或更改专用窗口数据，CLI 仍会优先复用现有业务会话，不修改其有效期。通过临时窗口新保存的业务会话最多复用 24 小时。请勿将此选项当作在公用电脑上完全不留凭据的模式。
- 普通 `logout` 只删除指定服务的加密会话和密钥。专用窗口可能仍有统一认证状态，下次登录可能自动进入原账号。执行 `logout --service ehall --forget-device` 会额外清空两站共用的专用 WebView 数据，但保留校园网独立的加密会话。要清除两站的本地登录数据，再执行 `logout --service selfservice`。上述操作不会撤销学校服务端的设备登记。
- 认证窗口仅允许预设的东大 HTTPS 主机。只选取符合本站范围的 HttpOnly Cookie。本机副本强制使用 Secure，SameSite 为 None 或未指定时收紧为 Lax，已有 Strict 保持不变。在第二个临时 WebView 重新读到完整仪表盘才允许保存。若站点要求其他凭据，返回失败并保留旧会话。
- 系统凭据库管理 32 字节随机密钥。两个服务各有独立密钥，加密文件位于系统用户配置目录下的 seu-cli-native/selfservice.v1.enc 和 seu-cli-native/ehall.v1.enc。使用 AES-256-GCM，绑定本服务和格式版本，普通会话按 Cookie 到期时间和学校服务端在线验证结果复用。之前的开发版没有记录认证窗口类型，其加密会话按普通会话处理。系统凭据库不可用时不会回退到明文。
- session 在线复核指定服务，不输出账户信息。会话被其他进程占用时返回 session_busy。
- 顶层 login 和 network login 的用途不同。后者仍是原有的校园网网关连接和后台重连机制，使用原有独立凭据。请勿把网关登录当成网页认证。
- 开发版还保留公开通知、学位与盲评指引、校园网网关和后台服务管理。以 schema 列出的命令为准。门户、校园卡和财务等业务在专用 WebView 内读取站点数据，按需加 `--interactive`。

## 教务和联合登录

```sh
./build/seu-cli-v1 login --service ehall
./build/seu-cli-v1 session --service ehall
./build/seu-cli-v1 academic timetable
./build/seu-cli-v1 academic exams
./build/seu-cli-v1 grades
```

也可使用 `login --service all`。两站都缺少会话时，认证窗口共享一次登录过程中的 WebView 数据，各自通过独立的临时窗口复核后才保存。仅一站缺失时不重新登录已验证的站点。不同站点的 Cookie 不相互复制。两次存储操作无法组成单个事务，若第二次保存失败会报告 partial_save。两个站点分别验证成功不等于已经核对了账号身份一致。

eHall 的 HTTP 回调会先被取消。只升级通过校验的登录回调或不带查询参数的固定落地页。认证票据不写入诊断。课表和考试均要求同源列表成功响应，单独看到空表或 HTTP 200 不算验证通过。

## 开发验收

```sh
go vet ./... && go test ./... && node scripts/test-bin.mjs
(cd native && go mod verify && go vet ./... && go test -count=1 ./...)
(cd native && SEU_TEST_PROFILE=1 go test -run TestNamedProfile -count=1 -v .)
(cd native && SEU_TEST_WEBVIEW=1 go test -count=1 -v .)
```

最后两条只在有桌面环境时运行。macOS 14 及以上的专用存储测试使用随机命名的测试会话和虚构域名，分五个进程验证 Cookie 和 localStorage 的写入、临时窗口隔离、跨进程读取、清除和确认清空。最后一条用真实的隐藏 WebView 加载合成 HTML 和测试 Cookie，验证默认登录、临时登录、联合登录、会话复用和隔离查询。测试不连接校园站点，不访问个人钥匙串或正式登录存储区。财务与场馆的测试在离线页面中模拟接口，核对令牌只用于站内请求，返回值不包含令牌或测试账号。真实联调应核对新旧查询的金额、单位、账期和字段，覆盖取消、验证码、受限网络、过期、并发、凭据库拒绝以及升级后读取。测试记录只保留状态和一致性结论。

正式切换前还需验证跨站认证、各业务真实数据和各平台发行包。开发版不会更改全局安装、Shell 配置或发布版本。

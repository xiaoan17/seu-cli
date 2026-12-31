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
3. 需要时仅对缺失的服务启动一次交互认证，由本人在窗口里处理。遇到验证码、VPN、权限拒绝或异常跳转时停止自动重试。检查取消后已有会话仍在。
4. 分别核对网络查询、课表、考试和成绩。对其他站点先运行查询，按需选择支持的 `--interactive`。禁止实际支付、提交报修、操作预约或提交评教。
5. 在隔离测试账号检查临时窗口、普通退出、忘记设备、过期、并发和系统凭据库拒绝。不要将真实业务回执、Cookie、令牌、账号或认证链接写入测试日志。

## macOS 钥匙串与安装包

`go test -run TestMac -count=1 ./native` 检查当前进程在访问模拟密钥期间的系统交互开关。模拟授权失败时应保留加密文件，且不启动校园登录。日常测试不要轮流用不同构建读取用户的真实密钥。升级测试应在专用测试账号中进行，分别核对相同签名、临时签名变化、拒绝授权和钥匙串锁定时的返回状态。

在 macOS 上运行下列命令可重新打包、检查二进制是否包含旧驱动、用临时目录离线安装本机 npm 包并校验文件。不会发布或修改全局安装。

```sh
npm run pack:release
node scripts/check-native.mjs
(cd dist/release && shasum -a 256 -c SHA256SUMS)
```

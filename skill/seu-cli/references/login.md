# 原生登录与会话

校园网自助和教务沿用同一份专用 WebView 数据，分别在线验证。直接查询时只在明确收到登录提示后尝试一次静默单点登录。若仍需本人认证，返回 `login_required`，不弹出窗口。

| 命令 | 行为 |
| --- | --- |
| `seu-cli login` | 优先在线复核校园网自助会话，成功时返回 `reused: true`。如需认证，先在后台等待单点登录跳转，停在认证页后才显示窗口 |
| `seu-cli login --service ehall` | 认证研究生教务，供课表、考试、成绩、证明类型使用 |
| `seu-cli login --service all` | 只为校园网自助和教务中缺失或明确失效的服务认证 |
| `seu-cli login --silent` | 尝试已有会话或单点登录，不显示认证窗口，可叠加服务参数 |
| `seu-cli session --service ehall` | 在线检查教务业务会话，不输出个人信息。省略服务参数时检查校园网自助 |
| `seu-cli portal apps --interactive` | 在需要统一认证时显示专用窗口，其他支持此参数的业务也可使用 |
| `seu-cli logout --service ehall` | 清除教务主机的 Cookie，暂停该服务的静默恢复，保留统一认证状态 |
| `seu-cli logout --forget-device` | 清除专用 WebView 的全部站点数据，两站均须重新执行普通登录 |

开发版使用 MyGO 专用 WebView 管理站点数据。CLI 不再访问系统钥匙串。登录成功后，CLI 把这次会话的 Cookie 留在专用 WebView 存储区内 8 小时，只限学校自己的域 `seu.edu.cn` 及其子域（含统一认证发在域上的票据 Cookie），未设置 SameSite 的 Cookie 按 Lax 写回；Cookie 不离开该存储区，也不写入系统凭据库，学校自己带过期时间的 Cookie 不改动。旧版加密文件及钥匙串条目保留原样，退出或忘记设备也不会清理它们。升级后若专用窗口没有有效登录态，需要本人重新认证。

站点 Cookie、localStorage 和设备标记由系统 WebView 管理。学校发的会话型 Cookie 原本随进程退出失效，登录成功时 CLI 会把它们留在专用存储区内 8 小时，所以关掉程序后再次查询仍可直接复用；超过这段时间、服务端提前失效或被 `--forget-device` 清空后，`login --silent` 不会恢复该服务，请本人执行普通 `login`。保留期从保留时起算 8 小时，已保留的 Cookie 不再延长期限；若某次成功操作又产生了新的会话 Cookie，则按同一规则再保留一次。保留成功时返回 `promotion: kept` 与 `promoted_cookies`，保留失败时返回 `promotion: failed` 与 `reuse: false`，表示这次登录成功但下次仍需认证。换账号时可用 `logout --forget-device` 清空整个专用窗口的数据，这不会撤销学校的设备登记。

`login --temporary` 仅在临时窗口验证本次登录，不给后续命令留下可复用的会话。由本人处理密码、验证码和设备信任，不要在聊天中传递这些信息。网关命令 `network login` 单独管理网络连接凭据。

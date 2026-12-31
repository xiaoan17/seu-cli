# state、退出码与处理动作

## 退出码

| 退出码 | 含义 | 处理 |
| --- | --- | --- |
| 0 | 成功（`state` 为 `ok`，或命令自己声明的成功态） | 正常解读 `data` |
| 1 | 业务操作失败或尚未完成 | 读 `state` 决定下一步，不要原样重试 |
| 2 | 参数用法错误 | 诊断在 stderr；用 `seu-cli schema <命令路径>` 修正参数后重跑 |

超时返回 `browser_timeout`，先检查网络，保留现有会话。

## 通用 state

| state | 含义 | 处理 |
| --- | --- | --- |
| `ok` | 成功 | 解读结果 |
| `login_required` | 当前服务需要认证 | 见 `login.md` |
| `session_busy` | 其他命令占用会话 | 等待其正常结束 |
| `navigation_blocked` | 跳转被阻止 | 不关闭安全检查 |
| `keychain_authorization_required` | macOS 要求用户授权当前程序访问业务密钥 | 停止自动重试。由本人核对程序来源后在系统窗口授权，不要索取密码或清理设备 |
| `credential_store_unavailable` | 无法访问凭据库 | 检查本机系统授权 |
| `browser_timeout` | 等待超时 | 检查网络 |
| `browser_error` | 页面操作失败 | 检查 WebView 和认证状态 |
| `catalog_unavailable` | `services --live` 读不到工作台 | **不是「没有服务」**；看 `reason` / `requires`，按 `fallback`（`seu-cli services`）读静态登记目录；`retryable` 为假时不要重试 |
| `error` | 命令内部错误 | 看 `message` |

## 「没有数据」与「没读出来」

这两类必须区分，不要把后者说成前者。

- **服务端自己声明为空**才算空：例如 `no_records`、`no_paid_records`、`no_invoices`、`not_registered`，以及 `empty: true` 且服务端 `count` / `total` / `totalSize` 也为 0。
- **核验不过**一律不算空：`structure_unverified`、`columns_unverified`、`fields_unverified`、`response_unverified`、`unverified`、`term_unverified`、`table_not_found`、`endpoint_missing`、`endpoint_not_allowed`。如实报告「读取失败/结构未核验」，不要报「没有记录」。
- `partial`：部分分组成功、部分失败，看 `failures` / `errors` 列出失败项。
- `truncated`：结果被截断，看 `pagination_semantics` 说明，不要当成全量。

## 通知源（`notices`）

`sources[]` 里每个源给出本次状态：

| 状态 | 含义 |
| --- | --- |
| `ok` | 抓取成功 |
| `http_error` / `network_error` / `timeout` | 请求层失败 |
| `parse_empty` | 页面结构变了或内容由脚本渲染，**不是**「今天没有通知」 |
| `bad_source` | 源登记有问题 |

另有三个计数用来区分「真的没通知」和「解析没抓到」：`undated_dropped`（有标题没日期）、`title_rejected`（标题长度不合规或形如电话、邮箱）、`future_dropped`（日期落在未来）。顶层 `state` 为 `partial` 时部分源失败，`errors` 列出失败源。

## 重试策略

- `login_required`：完成登录后重跑一次。
- `browser_timeout`、`network_error` 类：最多重试一次。
- 各类 `*_unverified` / `structure_unverified` / `columns_unverified` / `fields_unverified`、以及参数错误：**不要重试**，直接报告。
- 不要循环轮询；不要为了通过而放宽时限缺省值。

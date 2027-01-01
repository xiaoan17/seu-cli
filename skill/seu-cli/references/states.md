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
| `profile_clear_failed` | 清除窗口数据失败 | 不要假定已退出，检查 WebView 后再操作 |
| `session_storage_error` | 无法访问会话目录 | 检查本地配置目录权限 |
| `browser_timeout` | 等待超时 | 检查网络 |
| `browser_error` | 页面操作失败 | 检查 WebView 和认证状态 |
| `catalog_unavailable` | `services --live` 读不到工作台 | **不是「没有服务」**；看 `reason` / `requires`，按 `fallback`（`seu-cli services`）读静态登记目录；`retryable` 为假时不要重试 |
| `wiki_unavailable` | 读不到 SEU Wiki | **不是「没有动态」**；看 `reason`：`rate_limited` 按 `Retry-After` 等后重试，`service_unavailable` / `network_error` 稍后重试一次，`invalid_request` / `not_found` / `unreadable_reply` 不重试，直接报告 |
| `error` | 命令内部错误 | 看 `message` |

## 教务视图核验不过

课表、考试等教务视图只认实测过的页面证据。核验不过时返回下面的具体状态，**不是「没有数据」**，也不要重试：

| state | 含义 |
| --- | --- |
| `origin_unverified` / `route_unverified` | 页面不在预期的站点或入口路径 |
| `term_unverified` | 读不到唯一可见的学期控件 |
| `exams_data_unverified` / `empty_unverified` | 页面没有完成对应的列表请求 |
| `exams_table_unverified` / `exams_rows_unverified` | 表格或行结构与实测不符 |
| `timetable_entry_unverified` | 入口页没有唯一可见的「课表查看」链接 |
| `timetable_table_unverified` / `timetable_rows_unverified` | 详情表或行结构与实测不符 |
| `pending_table_unverified` / `pending_rows_unverified` | 未生成课表课程的表格或行结构与实测不符 |

`exams` 返回 `empty: true` 才是服务端声明的「本学期没有考试」。

`timetable_term_not_open`：页面自己声明当前学期课表暂未开放查询，**不是读取失败也不是核验不过**；等开放后重查，或用 `academic timetable --term` 查其他学期。

| state | 含义 | 处理 |
| --- | --- | --- |
| `term_not_found` | `--term` 写的学期不在页面学期列表里 | 用页面学期列表里的精确文案重试 |
| `term_unavailable` | 页面没有可用的学期切换控件 | 不要重试，直接报告 |
| `term_switch_timeout` | 切学期后页面迟迟没有就绪 | 检查网络后再试一次 |

`academic timetable` 成功时回传 `term`（`year` + `season`），并保证它就是 `--term` 请求的那个学期。

站点把链接或跳转写成明文 `http` 时，CLI 会取消该次导航，只在同一主机上改用 `https` 重放；主机不在本次命令的目的地名单内、带用户信息或带端口的一律拒绝并返回 `navigation_blocked`。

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

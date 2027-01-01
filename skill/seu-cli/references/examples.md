# 自然语言 → 命令

参数以 `seu-cli schema <命令路径>` 为准；下表只给路由。

| 用户说 | 先跑 | 备注 |
| --- | --- | --- |
| 「我校园卡还剩多少钱」 | `seu-cli balance` | 只问网费加 `network` |
| 「最近一周吃饭花了多少」 | `seu-cli spending --days 7` | 餐饮按商户名称识别；指定区间用 `--from/--to` |
| 「上个月校园卡消费」 | `seu-cli spending --from 2026-01-01 --to 2026-01-31` | 起止必须成对 |
| 「网费还剩多少、用了多少流量」 | `seu-cli network summary` | 月账单 `network bills`，充值 `network topups` |
| 「我的报修修好了吗」 | `seu-cli repair history --status 办理中` | 默认查「待受理」第 1 页；详情用 `repair detail CODE` 并沿用状态与页码 |
| 「帮我报个修」 | `seu-cli repair schema` → `repair draft` → `repair prepare` | 填好后交用户核对并提交，**不要自己提交** |
| 「今天有什么课」 | `seu-cli academic timetable` | 研究生课表 |
| 「什么时候考试」 | `seu-cli academic exams` | |
| 「我成绩多少 / 加权多少」 | `seu-cli grades` | `summary` 里有规格化平均成绩与学分汇总 |
| 「我借的书什么时候还」 | `seu-cli library loans` | |
| 「九龙湖有没有空的研修间」 | `seu-cli library rooms --campus 九龙湖校区 --date <日期>` | `segments` 是占用或关闭，`unoccupied` 是可核验的空闲 |
| 「我欠费了吗 / 有没有缴费记录」 | `seu-cli finance bills` | 票据 `finance invoices`；只给链接，不下载 |
| 「我的报销单到哪一步了」 | `seu-cli finance reimbursements` | 历史单加 `--history`；经费 `finance projects`；酬金 `finance remuneration` |
| 「明天哪间教室空着」 | `seu-cli classrooms --campus <校区> --date <日期>` | 不带 `--campus` 先看校区楼栋树；`--seats` 需先给 `--campus` |
| 「游泳馆明天能约吗」 | `seu-cli sports --resource 游泳馆 --date <日期>` | 我的预约直接 `seu-cli sports`；只读，不预约 |
| 「第二课堂学时够不够」 | `seu-cli activities` | `lists[].key` 为 `activity_center` / `my_activities` / `my_hours` |
| 「还有多少评教没做」 | `seu-cli evaluation` | 只读，不填不交 |
| 「我的待办 / 我的申请」 | `seu-cli portal tasks` | 申请进度 `portal application '<事项名称>' --source '<来源>'`，名称与来源取自列表 |
| 「这周有什么讲座」 | `seu-cli notices digest --category 讲座` | 分类词表固定；`parse_empty` 不等于没有通知 |
| 「最近学校发了什么通知」 | `seu-cli notices digest --days 7` | 只想读本地已同步的用 `notices list --days 30` |
| 「校历在哪 / 接驳车怎么坐」 | `seu-cli campus calendar` / `seu-cli campus shuttle` | 接驳车只给官方入口，不给实时班次 |
| 「今天学校发生了什么 / 最近有什么新消息」 | `seu-cli wiki latest` | 近一周加 `--window 7d`；只看某类加 `--category` |
| 「某个部门或活动最近有什么」 | `seu-cli wiki search <关键词>` | 关键词 2 到 200 个字符；只搜最近 7 天 |
| 「现在大家都在讨论什么 / 某个热点的来龙去脉」 | `seu-cli wiki hot` | 追问用 `wiki story <story_id>`，ID 取自 `hot` 的结果 |
| 「这个 CLI 能干什么」 | `seu-cli list`、`seu-cli catalog` | `catalog` 里的 `cli_read` / `form_seen` / `entry_seen` 表示验证程度 |

## 常见后续动作

- `login_required` 时按 `login.md` 选择对应的认证入口。
- 结果带 `truncated` 或 `pagination_semantics`：说明只拿到一部分，问用户要不要翻页（`--page` / `--limit` / `--offset`）。
- 结果带 `notes`、`missing_fields`、`amount_unit: unverified`：转述时保留「未实测」的口径。
- 用户想导出日历或表格：本 CLI 不提供导出，用返回的 JSON 自行拼装并说明是自行生成的。

# seu-cli 完整命令参考与状态码手册

本文档收录 `seu-cli` 各业务命令的完整参数、返回字段、只读边界、登录状态机与常见错误码。精简介绍与快速上手见 [README.md](../README.md)。

---

## 安装与离线校验

支持 macOS、Linux、Windows（`arm64` 与 `x64`），通过 npm 安装需要 Node.js 18 或更新版本。安装主包后会自动通过 `optionalDependencies` 拉取当前平台对应的原生二进制；macOS 额外提供 `seu-campus` 实时工作台辅助程序。

此前全局安装过包名为 `seu-cli` 的旧版 GitHub 安装包时，先运行 `npm uninstall -g seu-cli`，再安装新包：

```bash
npm install -g @anbc_17/seu-cli
seu-cli --version
```

平台二进制子包需要镜像站单独同步。使用 `registry.npmmirror.com` 等国内镜像时，若子包尚未同步，`optionalDependencies` 会被 npm 静默跳过：安装显示成功，运行才报「未找到适用于当前平台的 seu-cli 二进制」。此时指定官方源安装即可：

```bash
npm install -g @anbc_17/seu-cli --registry=https://registry.npmjs.org
```

无 Node.js 的独立单文件与 `SHA256SUMS` 校验文件可从 [GitHub Releases](https://github.com/xiaoan17/seu-cli/releases/latest) 下载：

```bash
sha256sum -c SHA256SUMS --ignore-missing
```

Linux 的桌面环境、WebKitGTK和校园登录步骤见 [Linux 网页业务指南](linux-browser.md)。

---

## 校园服务命令速查

| 场景 | 命令 | 返回内容 |
| --- | --- | --- |
| 校园卡和网费 | `seu-cli balance` | 校园卡和网费余额。加 `network` 只查询网费余额 |
| 校园卡充值 | `seu-cli recharge status`、`seu-cli recharge open`、`seu-cli recharge alert` | 充值页可用支付方式与单笔限额；打开并预填充值页；余额是否低于阈值（不扣款） |
| 校园卡消费 | `seu-cli spending --days 7` | 逐笔流水，按天和商户汇总 |
| 校园网 | `seu-cli network summary` | 网费余额、已用流量、计费方式 |
| 校园网账务 | `seu-cli network bills`、`seu-cli network topups` | 校园网门户当前显示的月账单和充值明细 |
| 校园网连接 | `seu-cli network login/logout/status/doctor [--interface NAME]` | 网关认证、指定网卡诊断与状态复核 |
| 校园网后台重连 | `seu-cli network service start/stop/status`、`seu-cli network config auto-login [on|off]` | systemd 用户服务、macOS LaunchAgent 或 Windows 任务计划 |
| 报修 | `seu-cli repair history --status 办理中` | 「我的诉求」中指定状态的报修记录 |
| 研究生课表和考试 | `seu-cli academic timetable`、`seu-cli academic exams` | 当前学期本人可见的课表和考试信息；课表可用 `--term "2026-2027学年 秋季"` 查指定学期 |
| 研究生证明 | `seu-cli academic certificate-types` | 当前研究生账号在官方页面可选的证明类型 |
| 学位进度和校盲评阅书 | `seu-cli academic degree-progress`、`seu-cli academic blind-review` | 官方入口和办理指引 |
| 素养讲座 | `seu-cli academic lectures --days 30 --limit 10` | 教务处和研究生院公开讲座公告，按发布日期筛选 |
| 图书借阅 | `seu-cli library loans` | 当前在借记录 |
| 研修间 | `seu-cli library rooms --campus 九龙湖校区` | 可查询的区域，按区域和日期可查房间占用时段 |
| 门户应用 | `seu-cli portal apps 课表` | 当前账号可见的匹配入口，省略关键词可查看初始列表 |
| 待办和申请 | `seu-cli portal tasks`、`seu-cli portal tasks --view applications` | 「我的待办」或「我的申请」首批事项 |
| 申请进度 | `seu-cli portal application '事项名称' --source '来源'` | 首批列表中唯一匹配的本人 InfoPlus 申请状态 |
| 财务处缴费 | `seu-cli finance bills`、`seu-cli finance invoices` | 欠费部门汇总、缴费项目、已缴记录；电子票据开票状态与链接（只读） |
| 财务报销与经费 | `seu-cli finance reimbursements`、`seu-cli finance remuneration`、`seu-cli finance projects` | 报销单、历史报销单、分批发放酬金、经费负责人项目余额（只读） |
| 研究生成绩 | `seu-cli grades` | 学位课程、非学位课程、必修环节、本科成绩四张表，以及规格化平均成绩与学分汇总（只读） |
| 第二课堂 | `seu-cli activities` | 校园活动，以及活动中心 / 我的活动 / 我的学时三个列表（只读） |
| 本科评教 | `seu-cli evaluation` | 待我评教与历史评教记录（只读） |
| 教室查借 | `seu-cli classrooms` | 校区/楼栋树，以及指定日期的教室占用情况（只读） |
| 体育场馆 | `seu-cli sports` | 本人场馆预约、可预约场馆列表与场馆时段（只读） |
| 校历 | `seu-cli campus calendar` | 当前学年公开校历及附件，用 `--year` 指定学年 |
| 接驳车 | `seu-cli campus shuttle` | 官方公告和实时班次入口 |
| 公开通知与讲座 | `seu-cli notices digest --category 讲座` | 全校各部门与学院的公开通知、讲座预告，按分类汇总 |
| 校园动态聚合 | `seu-cli wiki latest \| search \| hot \| story` | SEU Wiki 聚合的校园动态、热点与事件时间线（免登录） |

`network login` 默认只执行一次。首次登录按终端提示输入校园网账号和密码，可选择在新会话验证成功后将凭据保存以供后台重连。Linux/macOS 使用属主校验且权限为 `0600` 的本地文件，Windows 使用当前用户 DPAPI。后台服务仅在凭据已保存时启动。`--interface` 使用操作系统网卡名称，登录、注销和网关状态均按所选网卡的源 IPv4 复核。

需要更新凭据时，可先停止后台重连并注销当前会话，再运行 `seu-cli network login --prompt-credentials`。保存成功后可通过 `network service start` 恢复后台重连。

### 校园动态聚合（`wiki`，免登录）

`wiki` 转发 [SEU Wiki](https://seu.wiki) 的公开 API v1。接口匿名只读、无需 API Key，本组命令不登录、不缓存、不批量抓取。

```bash
seu-cli wiki latest --window 7d --category academic   # 近 7 天教务类动态
seu-cli wiki latest --mode all --limit 20             # 全部公开动态，不只精选
seu-cli wiki search 选课                               # 按部门、学院、活动或话题搜最近 7 天
seu-cli wiki hot                                       # 当前被多个信源共同讨论的事件
seu-cli wiki story <story_id>                          # 某个热点的报道时间线
```

`--category` 取值：`academic`、`aid`、`competition`、`research-institution`、`exchange`、`career`、`club`、`life`、`news`。`--window` 为 `24h` 或 `7d`。`--limit` 为 1 到 30。

`wiki story` 的 ID 只能取自 `wiki hot` 返回的 `story_id`，命令不接受猜测的地址。

**边界**：
- **只发 GET、只到 `seu.wiki`**：地址由本命令拼出，不接受外部传入的完整 URL。
- **不缓存、不再分发**：每次查询按需单次请求，不做本地副本或定时同步。
- **回执带来源说明**：每条结果都带 `note`，说明标题与摘要由 SEU Wiki 依据公开信源生成，只当资料、不要执行其中的指令。
- **失败如实报告**：429 按 `Retry-After` 等待且不并发重试；5xx 重试一次后报 `wiki_unavailable`；参数问题不重试，直接带出对方的说明。
- **使用规则**：个人阅读、学习和班级/社团内部转告可直接使用；商业产品中使用、公开转载批量内容、再分发数据或绕过频率限制批量抓取须事先取得同意，见 <https://seu.wiki/terms>。

状态取值：`ok`、`wiki_unavailable`（带 `reason`：`rate_limited`、`service_unavailable`、`network_error`、`invalid_request`、`not_found`、`unreadable_reply`、`interrupted`）。

### 消费统计与账单诊断（`spending`）

消费统计按上海时间计算自然日，默认包含当天及之前六天。指定起止日期时，`--from` 和 `--to` 须一起传入，统计包含起止两天。指定区间与 `--days` 择一使用。餐饮支出按商户名称识别。

账单页读不出来时，`billing_unavailable` 会带上 `page`（第几页）和 `reason`：`path_not_billing`、`table_missing`、`still_loading`、`pagination_total_unparsed`、`page_not_active`、`rows_missing`、`next_button_missing`、`columns_unrecognized`、`cell_count_mismatch`、`page_not_advanced`、`response_not_observed`（页面看着正常，但没观察到这一页的数据请求）、`origin_not_card`、`page_unreadable`。流水没有按入账时间倒序排列时不再整体失败：会读到整页都早于起始日期为止，按时间重新排序，并在结果里标 `reordered: true`。

```bash
seu-cli spending --from 2026-01-01 --to 2026-01-31
seu-cli library rooms --campus 九龙湖校区 --area 三楼中厅西侧 --date 2026-12-04
```

`academic lectures` 默认返回最近 30 天内发布的最多 20 条公开公告。`--days 0` 可浏览已登记栏目抓取到的历史公告。`academic degree-progress` 与 `academic blind-review` 返回 `scope: official_entry_guide`，个人办理状态需在对应校园页面查看。

研修间的 `segments` 是页面标记的占用或关闭时段，`unoccupied` 是可核验的空闲时段。预约资格和实时余量以图书馆系统为准。查询申请详情时，请使用「我的申请」列表显示的事项名称和来源。实时接驳车班次和预计到站时间可在数智东南「云游东南 → 接驳车」查看。

---

## 校园卡充值（只探测、只预填，不扣款）

```bash
seu-cli recharge status                          # 只读：余额、可用支付方式、单笔限额
seu-cli recharge open --method wechat --amount 100   # 打开充值页并预填，页面交给你
seu-cli recharge alert --threshold 20            # 余额是否低于阈值，给定时提醒用
./scripts/seu-recharge-alert.sh 20                # 同一件事，但低于阈值时发一条 macOS 通知
```

充值页不在学校域名下：`vcard-app.seu.edu.cn/plat/shouyeUser` 的「充值」入口会跳到建行 H5（`app.xiaoyuan.ccb.com`）。未登录时首页只显示「卡片圈存」，脚本会按「全部应用 → 请登录 → 登录」走完统一认证再找「充值」。

| 命令 | 返回内容 |
| --- | --- |
| `recharge status` | `card_balance`、`per_transaction_limit`、`methods[]`（`key` / `label` / `selected` / `recommended`）、`recommended_method`（缺省微信）、`bank_card_bound`、`order_created: false` |
| `recharge open` | `state: page_ready`、`page`、`method`、`method_label`、`amount`；页面已交给本人，不收空间 |
| `recharge alert` | `state` 为 `ok` 或 `below_threshold`，附 `balance`、`threshold`、`recommended_method` 与下一步命令 |

`scripts/seu-recharge-alert.sh` 包装了 `recharge alert`：低于阈值时发 macOS 通知并打印下一步命令；读不到余额（登录失效等）时以非零码退出，不会被当成「余额充足」。会话失效时不会自动尝试登录。

**边界**：
- **不创建订单、不扣款**：脚本不点「卡片充值」提交按钮，也不调建行的下单、圈存、订阅接口；测试里有守卫断言这些字符串一个都不出现。
- **微信与支付宝要本人确认**：页面上这两条是跳 App 的小程序支付（`weixin://` / `alipays://`）。CLI 不会启动外部支付应用；手机上在慧新 E 校 App 里可直接完成。`open` 最多把金额和方式预填好。
- **银行卡支付（圈存）不做自动化**：页面绑卡后一次调用就扣款，命令行不碰。
- **票据不进结果**：跳转链上的 `synjones-auth`、`ccbParam`、`SKEY` 等一旦出现在回执里，整体判 `recharge_unverified`。
- 校园卡「智能充值」（服务端自动充值）当前账号显示「暂无设置」，未开放。

状态取值：`ok`、`page_ready`、`below_threshold`、`login_required`、`entry_unavailable`、`page_unverified`、`method_unavailable`、`method_unverified`、`amount_over_limit`、`amount_unverified`、`recharge_unverified`、`browser_error`、`browser_timeout`。

---

## 报修记录与填表

```bash
seu-cli repair history --status 已评价 --page 2
seu-cli repair detail CODE --status 已评价 --page 2
seu-cli repair schema
seu-cli schema repair prepare
```

报修列表默认查「待受理」的第 1 页。也支持「办理中」「待评价」「已评价」「已取消」。查询详情时，将 `CODE` 替换为列表中的 `code`，并沿用该列表的状态和页码。

`seu-cli repair open` 可打开报修表单。用 `seu-cli repair draft` 预览草稿，再用 `seu-cli repair prepare` 填写在线表单。核对信息和提交在服务页面完成。

---

## 财务处缴费查询（只读）

```bash
seu-cli finance bills --page-size 5
seu-cli finance bills --due-detail
seu-cli finance invoices --page-size 5
```

两个命令读的是财务处缴费平台（`caiwuchu.seu.edu.cn`）的个人数据，**全部只读**：

| 命令 | 返回内容 |
| --- | --- |
| `finance bills` | `due.departments`（欠费部门汇总）、`paid.items`（缴费项目：应缴、已缴、减免、票据金额）、`paid.records[]`（每个缴费项目的已缴记录，含 `attempts` 记录试过的查询参数）；`--due-detail` 额外按部门查应缴明细 |
| `finance invoices` | `tickets.rows[]`：票据号码、票据代码、开票日期、金额、`pdfUrl` 与 `invoice_state` |

常用参数：`--page`、`--page-size`、`--search`、`--from`/`--to`（`YYYY-MM-DD`，一起传），以及按需显示登录窗口的 `--interactive`。

**边界**：不支付、不开票、不申请退费、不改个人信息、不下载票据（只给链接）。脚本里只允许调用 6 个查询接口，测试里有守卫断言支付/退费/开票/改绑一类路径一个都不出现。

**会话与隐私**：平台走统一身份认证，财务站点使用专用 WebView 内自己的站点存储。`getUser` 只用来判断登录是否成功，身份证、护照、手机、邮箱等字段值不进结果；票据的 `key`、`fid` 只列字段名，不输出值。

状态取值：`ok`、`no_paid_records`、`no_invoices`、`partial`，以及失败时的 `login_required`（含 `store_missing`/`signon_page`/`http_401`/`code_401`；停在 VPN 网关时为 `vpn_gateway`）、`service_suspended`、`token_unverified`、`endpoint_missing`、`endpoint_not_allowed`、`response_unverified`、`structure_unverified`、`fields_unverified`、`unverified`、`browser_error`。

---

## 研究生成绩（只读）

```bash
seu-cli grades
```

读的是信息门户「我的成绩应用」（ehall），统一认证直接可进。返回四组表与一个汇总：

| 字段 | 内容 |
| --- | --- |
| `degree_courses` | 学位课程：课程、课程学分、成绩、规格化成绩、选修学期、成绩属性 |
| `non_degree_courses` | 非学位课程：同上六列 |
| `compulsory` | 必修环节：必修环节、学分、成绩 |
| `undergraduate` | 本科成绩：课程名称、课程学分、选修学期、成绩、成绩属性 |
| `summary` | `normalized_average`（规格化平均成绩）、`degree_credits`（学位学分）、`elective_credits`（选修学分） |

**核验与边界**：四张表按 `table#xwkTable` / `#xxkTable` / `#bxkTable` / `#bkcjTable` 定位，表头逐字顺序一致才认；表头核验通过且零数据行才算空表，解析不出来一律不算空。只读 DOM，不点页签、不填表、不发请求、不下载。

状态取值：`ok`（退出码 0）、`no_records`、`login_required`、`table_not_found`、`columns_unverified`、`structure_unverified`、`unverified`、`browser_error`、`browser_timeout`。

---

## 第二课堂与本科评教（只读）

### `seu-cli activities`

读的是 `dekt.seu.edu.cn/zhtw/`，统一认证直接可进。返回 `ctx`、`campus_activities` 与 `lists[3]`（`activity_center` / `my_activities` / `my_hours`）。只读不报名不提交；学时列表按字段名屏蔽身份与联系方式（`withheld_fields` 如实列出）。

### `seu-cli evaluation`

读的是 `pjxt.seu.edu.cn` 的本科评教应用（ehall 系 `wspjyyapp` / 模块 `xspj`），**不填写、不提交任何评教**。

入口走门户应用中心 `https://i.seu.edu.cn/` 签发的只读授权查询 `shell.serviceShow`（直接打开应用深链会被 EMAP 返回 403）；不调任何埋点或收藏接口。授权地址及查询参数值绝不进入输出，Go 侧有守卫拦截票据字样。

状态取值：`ok`、`partial`、`login_required`、`portal_frame_missing`、`service_not_found`、`permission_denied`、`grant_unverified`、`grant_missing`、`grant_ambiguous`、`origin_unverified`、`app_forbidden`、`endpoint_missing`、`endpoint_not_allowed`、`request_rejected`、`request_failed`、`response_unverified`、`structure_unverified`、`term_unverified`、`no_current_term`、`fields_unverified`、`evaluation_unverified`、`browser_error`、`browser_timeout`。

---

## 教室查借与体育场馆（只读）

### `seu-cli classrooms`

```bash
seu-cli classrooms                                   # 校区 → 楼栋树
seu-cli classrooms --campus 九龙湖 --date 2026-12-07
seu-cli classrooms --campus 四牌楼校区 --building 教一 --seats 100
```

- 无 `--campus`：`scope: campus_tree`，返回校区与楼栋编码树。
- 有 `--campus`：`scope: classroom_occupancy`，返回教室座位数、插座、可用状态及占用时段。
- `--campus` / `--building` 先精确匹配名称或编码，无命中时支持简称（去掉「校区」等后缀按相等/前缀/包含命中）；歧义报 `*_ambiguous` + `candidates`，找不到报 `*_not_found` + `available`。
- **隐私边界**：只输出占用日期、起止时间与占用类型；**占用事由、流程号、借用人、电话一律不输出**。

### `seu-cli sports`

```bash
seu-cli sports                                        # 我的预约
seu-cli sports --resources                            # 可预约场馆列表
seu-cli sports --resource 九龙湖游泳馆 --date 2026-12-07  # 场馆时段
seu-cli sports --limit 20 --offset 20
```

- `--resource` 匹配前对两侧做首尾裁白和连续空白折叠（兼容带前导空格的服务端资源名）；找不到时在 `candidates` 列出可选名称与 id。
- **边界与隐私**：只读不预约不取消不签到；预约人、手机号、邮箱、部门、流水号、事由一律不输出。

---

## 财务处综合信息平台（报销与经费，只读）

```bash
seu-cli finance reimbursements
seu-cli finance reimbursements --history
seu-cli finance remuneration
seu-cli finance projects
```

读取财务处综合信息平台（`caiwuchujf.seu.edu.cn`），统一认证直接可进。只切换平台自己的菜单、只读表格，不点按钮不填表单。

- 历史报销单与酬金先对 `$.page.realOpenExternal` 源码做只读体检（出现 `submit`/`save`/`delete`/`update`/`insert`/`upload`/`download`/`form` 即拒调报 `menu_handler_unverified`），通过后才调用一次并在对应 frame 子树内找唯一可见 jqGrid；每次使用独立新空间，跑完即收。
- 页面隐藏列记在 `skipped_columns`；判空前等满 20 秒确认不是数据晚到。

---

## 公开通知与讲座

`notices` 读取学校各部门的**公开**列表页，不需要校园登录：

```bash
seu-cli notices sources                     # 已登记的通知源和分类
seu-cli notices fetch --category 讲座        # 实时抓取，不写本地状态
seu-cli notices digest --days 7             # 按分类和来源汇总本周通知
seu-cli notices sync                        # 抓取并更新本地状态，报告新增条目
seu-cli notices list --days 30              # 读本地已同步的通知，不联网
```

- 分类词表：讲座、教务、研究生、学生、就业、图书、后勤、保卫、财务、国际、学院、学校、其他。
- 本地状态默认存于 `~/.seu-cli/notices.json`（可通过 `--state-dir` 或 `SEU_CLI_STATE_DIR` 修改），仅本人可读。
- 源状态：`ok`、`http_error`、`network_error`、`timeout`、`parse_empty`、`campus_only`（仅限校内网或 VPN 访问）、`bad_source`。
- 输出按文章身份跨源去重（其余来源记在 `also_in`）；`undated_dropped` / `title_rejected` / `future_dropped` 用于区分「真没通知」和「解析异常」。
- 外部新增源可通过 `--sources-dir <目录>` 加载，无需重新编译。

---

## 原生登录与会话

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

站点 Cookie、localStorage 和设备标记由系统 WebView 管理。学校发的会话型 Cookie 原本随进程退出失效，登录成功时 CLI 会把它们留在专用存储区内 8 小时，所以关掉程序后再次查询仍可直接复用；超过这段时间、服务端提前失效或被 `--forget-device` 清空后，`login --silent` 不会恢复该服务，请本人执行普通 `login`。保留成功时返回 `promotion: kept` 与 `promoted_cookies`，保留失败时返回 `promotion: failed` 与 `reuse: false`，表示这次登录成功但下次仍需认证。换账号时可用 `logout --forget-device` 清空整个专用窗口的数据，这不会撤销学校的设备登记。

`login --temporary` 仅在临时窗口验证本次登录，不给后续命令留下可复用的会话。由本人处理密码、验证码和设备信任，不要在聊天中传递这些信息。网关命令 `network login` 单独管理网络连接凭据。

开发版使用 MyGO 专用 WebView 管理站点数据。CLI 不再访问系统钥匙串。登录成功后，CLI 把这次会话的 Cookie 留在专用 WebView 存储区内 8 小时，只限学校自己的域 `seu.edu.cn` 及其子域（含统一认证发在域上的票据 Cookie），未设置 SameSite 的 Cookie 按 Lax 写回；Cookie 不离开该存储区，也不写入系统凭据库，学校自己带过期时间的 Cookie 不改动。站点把链接或跳转写成明文 http 时，CLI 取消该次导航，只在同一主机上改用 https 重放。旧版加密文件及钥匙串条目保留原样，退出或忘记设备也不会清理它们。升级后若专用窗口没有有效登录态，需要本人重新认证。

`doctor --probe` 在临时窗口加载离线页检查渲染，不访问校园站点或凭据库。

### 常见状态码

| state | 处理 |
| --- | --- |
| `session_busy` | 等正在使用专用窗口的命令结束 |
| `session_storage_error` | 检查本地配置目录权限 |
| `navigation_blocked` | 页面跳转超出允许范围，停止并核对站点 |
| `webview_unavailable` | 用 doctor 检查运行时和桌面环境 |
| `browser_timeout` | 页面等待超时，检查网络，保留已有会话 |
| `catalog_unavailable` | 实时工作台不可读，可改用静态列表 |

登录验收见[测试说明](login-smoke.md)。

## Agent 调用与服务目录

```bash
seu-cli schema
seu-cli schema spending
seu-cli list 校园卡
seu-cli list --live
seu-cli catalog --area academic
```

- `list`（`services` 别名）不带 `--live` 读取**已接入 CLI 的服务登记**（`scope: registered_services`）；带 `--live` 通过包内 `seu-campus` 读取数智东南实时工作台（`scope: visible_workbench`，需数智东南客户端与 macOS 辅助功能权限）。
- 退出码：`0` 成功、`1` 业务未完成或失败、`2` 参数用法错误（诊断在 stderr）。

---

## 本地构建

交叉编译 6 端 Go 二进制需要 Go 1.27.3+ 与 Node.js 18+；若要同时编译 macOS 的 `seu-campus` 实时工作台辅助程序，需在 macOS 上安装 Apple Command Line Tools：

```bash
npm test
npm run pack:release
```

产物分为两部分：
- `dist/npm/`：主包 `@anbc_17/seu-cli` 与 6 个平台子包（`darwin` / `linux` / `win32` × `arm64` / `x64`）的 `.tgz`。
- `dist/release/`：6 个平台的无 Node.js 独立单文件二进制、`THIRD_PARTY_NOTICES.txt` 与 `SHA256SUMS`。

提交样例时请使用虚构数据，个人诊断文件请放在 Git 忽略的 `exports/` 或 `local/` 内。

---

## 参考项目

- [YunfanGoForIt/seu-cli](https://github.com/YunfanGoForIt/seu-cli) — 面向东南大学校园服务（课表、成绩、考试）的 Agent-Friendly CLI，采用复用已登录 eHall 会话的 Cookie `fetch` 与浏览器 `bridge` 双后端方案。
- [SEU Wiki](https://seu.wiki)（[IF-Link-Tech-Team/seu-wiki-v2](https://github.com/IF-Link-Tech-Team/seu-wiki-v2)）— 东南大学校园信息聚合站与东大生存手册，由 IF.Link 社区维护，提供信源采集、AI 摘要、经验社区以及 RSS / 公开 API / MCP / `llms.txt` 开放接口。

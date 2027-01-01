<div align="center">

<img src="docs/assets/og-main.png" alt="seu-cli — 让 AI Agent 安全接管东大校园日常" width="100%" />

# seu-cli

**东南大学校园服务命令行工具（macOS、Linux、Windows）· 为师生与 AI Agent 打造的只读优先 JSON 接口**

<p>
  <a href="https://www.npmjs.com/package/@anbc_17/seu-cli"><img src="https://img.shields.io/npm/v/@anbc_17/seu-cli?color=136847&label=npm" alt="npm version" /></a>
  <a href="https://github.com/xiaoan17/seu-cli/releases/latest"><img src="https://img.shields.io/github/v/release/xiaoan17/seu-cli?color=0E4A33&label=release" alt="GitHub Release" /></a>
  <a href="https://github.com/xiaoan17/seu-cli/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xiaoan17/seu-cli/ci.yml?branch=main&label=CI" alt="CI" /></a>
  <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-11211B" alt="macOS, Linux, and Windows" />
  <img src="https://img.shields.io/badge/node-%3E%3D18-1D8A5E" alt="Node.js 18+" />
  <img src="https://img.shields.io/badge/safety-Read--Only%20First-D4A143" alt="Read-Only First" />
</p>

<p>
  <a href="#安装与快速开始">快速安装</a> ·
  <a href="#核心能力板块">核心板块</a> ·
  <a href="#给-ai-agent-的一键-prompt">Agent 接入</a> ·
  <a href="#安全与隐私边界">安全边界</a> ·
  <a href="docs/reference.md">完整命令手册</a> ·
  <a href="https://www.nmscholar.fun/">宁梦未来</a>
</p>

</div>

---

## 安装与快速开始

**v2.0.0 使用 MyGO 和系统 WebView。** 网页业务不再依赖 Ego Lite 或 ego-browser。已有用户请先阅读 [2.0 升级说明](docs/releases/v2.0.0.md)。旧版源码保留在 [archive/v0.13.0](https://github.com/xiaoan17/seu-cli/tree/archive/v0.13.0) 分支。

**版本号自 2027.1.1 起改用年份加月份加当月序号**（2027.1.1 即 2027 年 1 月第 1 版）。门户、校园卡、待办与报修的修复以及新增的 `wiki` 命令组见 [2027.1.1 发版说明](docs/releases/v2027.1.1.md)。

### npm 全局安装（macOS / Linux / Windows）

需要 **Node.js 18+**，支持 **macOS / Linux / Windows（arm64 与 x64）**。安装主包时会通过 `optionalDependencies` 自动按平台拉取对应原生二进制；macOS 额外附带 `seu-campus` 实时工作台辅助程序。

```bash
npm install -g @anbc_17/seu-cli
```

> 离线安装、无 Node.js 独立单文件与 SHA-256 校验见 [GitHub Releases](https://github.com/xiaoan17/seu-cli/releases)；若曾装过旧包名 `seu-cli`，先执行 `npm uninstall -g seu-cli`。

> **国内镜像用户注意**：平台二进制子包需要镜像站单独同步，尚未同步时 `optionalDependencies` 会被 npm 静默跳过——安装显示成功，运行才报「未找到适用于当前平台的 seu-cli 二进制」。遇到这种情况请指定官方源安装：
>
> ```bash
> npm install -g @anbc_17/seu-cli --registry=https://registry.npmjs.org
> ```

```bash
seu-cli doctor                               # 检测原生 WebView 运行时
seu-cli list                                 # 查看已接入的 20 项服务
seu-cli spending --days 7                    # 查近 7 天校园卡消费与商户汇总
seu-cli classrooms --campus 九龙湖 --building 教一  # 简称查当日空闲教室
seu-cli notices digest --category 讲座        # 聚合全校公开讲座通知（免登录）
seu-cli wiki latest --window 7d            # SEU Wiki 聚合的近 7 天校园动态（免登录）
```

网页业务使用 MyGO 和系统 WebView。校园网自助用 `seu-cli login`，教务用 `seu-cli login --service ehall`。门户、校园卡、财务等命令可按 `schema` 提示加 `--interactive`，由本人完成认证。日常直接运行查询，无需先执行 `login`。普通会话不再按本地 24 小时强制失效，学校仍可要求重新认证。主动登录优先尝试后台单点登录，停在认证页时才显示窗口。详见[登录与会话](docs/reference.md#原生登录与会话)。

---

### 独立程序（无 Node.js 环境）

从 [GitHub Releases](https://github.com/xiaoan17/seu-cli/releases) 下载对应平台的压缩包，按 `SHA256SUMS` 校验后解压。保留程序名 `seu-cli` 或 `seu-cli.exe`，方便后续版本复用专用 WebView 数据。macOS 用户如需 `list --live`，请同时保留 `seu-campus`。本地构建步骤见 [原生 CLI 说明](native/README.md)。

从源码构建 Linux 单文件需要 Go 1.27.3+、Node.js 18+ 和 `sha256sum`，也可直接运行 `npm run pack:release`（macOS 上）一次性产出全平台独立单文件与 `SHA256SUMS` 到 `dist/release/`：

```bash
sh scripts/build-linux.sh
(cd dist && sha256sum --check SHA256SUMS)
install -Dm755 dist/seu-cli-linux-amd64 "$HOME/.local/bin/seu-cli"
"$HOME/.local/bin/seu-cli" doctor
```

直接运行单文件无需 Node.js。`schema`、静态 `list`、`catalog`、`notices` 和 `repair draft` 可在无桌面环境运行。网页业务使用 macOS WKWebView、Windows WebView2 或 Linux WebKitGTK。实时工作台 `list --live` 仍依赖 macOS 辅助程序。详见 [Linux 网页业务指南](docs/linux-browser.md)。

开发版使用 MyGO 专用 WebView 管理站点数据。CLI 不再访问系统钥匙串。登录成功后，CLI 把这次会话的 Cookie 留在专用 WebView 存储区内 8 小时，只限学校自己的域 `seu.edu.cn` 及其子域（含统一认证发在域上的票据 Cookie），未设置 SameSite 的 Cookie 按 Lax 写回；Cookie 不离开该存储区，也不写入系统凭据库，学校自己带过期时间的 Cookie 不改动。旧版加密文件及钥匙串条目保留原样，退出或忘记设备也不会清理它们。升级后若专用窗口没有有效登录态，需要本人重新认证。

`doctor --probe` 在临时窗口加载离线页检查渲染，不访问校园站点或凭据库。

## 核心能力板块

已接入 **20 项** 东南大学高频校园服务，所有业务命令统一输出结构化 JSON（退出码 `0` 成功 / `1` 业务未完成 / `2` 参数错误）：

| 板块 | 高亮命令 | 做什么 |
| --- | --- | --- |
| **校园卡 & 充值** | `balance` · `spending` · `recharge status \| open \| alert` | 查余额、按日/商户统计消费、低余额通知；充值页只读探测与预填，**绝不自动扣款** |
| **教务 & 研究生** | `grades` · `academic timetable \| exams \| lectures \| certificate-types` · `evaluation` | 研究生成绩与学分汇总、课表考试、可选证明、讲座公告与本科评教状态 |
| **教室 & 场馆** | `classrooms --campus 九龙湖` · `sports --resources` · `activities` | 校区/楼宇简称查教室占用、场馆预约与时段查询、第二课堂学时 |
| **财务 & 科研经费** | `finance bills \| invoices` · `finance reimbursements \| remuneration \| projects` | 缴费欠费与电子票据、在办/历史报销单、酬金发放与经费负责人余额 |
| **校园网 · 报修 · 图书** | `network summary \| bills` · `repair history \| prepare` · `library loans \| rooms` | 网费流量账单、报修追踪与表单预填（交本人提交）、图书在借与研修间时段 |
| **公开通知 & 门户** | `notices digest \| sync` · `portal apps \| tasks` · `campus calendar \| shuttle` | 免登录聚合全校多部门公告讲座、门户待办申请、校历与接驳车入口 |
| **校园动态聚合** | `wiki latest \| search \| hot \| story` | 免登录查询 SEU Wiki 聚合的校园动态、热点与事件时间线 |

---

## 给 AI Agent 的一键 Prompt

仓库内置可直接挂载的 Agent Skill（[`skill/seu-cli/SKILL.md`](skill/seu-cli/SKILL.md)），也可以把下面这段直接发给 Claude Code / Codex 等带终端权限的 Agent（把最后一行换成你的需求）：

```text
请在我的电脑上安装并使用 seu-cli（https://github.com/xiaoan17/seu-cli）。

1. 确认系统是 macOS / Linux / Windows 且 Node.js >= 18，未安装时运行 npm install -g @anbc_17/seu-cli。
2. 先运行 seu-cli doctor 和 seu-cli list，调用具体命令前用 seu-cli schema <命令> 确认参数与影响。
3. 若查询需要登录，根据 schema 使用对应的 login 或 --interactive，让我在本机窗口完成认证。
4. 仅依据命令返回的 JSON 汇报结论或具体阻塞状态；充值与报修仅预填，提交交由我本人完成。

我的任务是查最近 7 天的校园卡消费，告诉我总额和消费金额最高的三个商户。
```

---

## 安全与隐私边界

- **只读优先，绝不越权**：所有查询不点提交、不改筛选；充值（`recharge open`）与报修（`repair prepare`）仅做到预填，最终扣款与提交强制交回本人。
- **隐私与票据硬守卫**：自动剥离借用人、手机号、邮箱、事由等无关字段；认证票据与支付跳转链一旦泄漏进回执，Go 侧直接判 `*_unverified` 拦截。
- **绝不把报错当「无数据」**：仅服务端明确声明为空才返回空；遇到页面变动、分页异常或停在 VPN 网关（`vpn_gateway` / `campus_only`）均输出可定位诊断码。
- **凭据按用途保护**：校园网自助和教务使用专用 WebView 保存站点登录状态，使用 logout --forget-device 清理。校园网后台重连凭据仅在用户明确选择保存后持久化，Linux/macOS 使用仅当前用户可读写的文件，Windows 使用当前用户 DPAPI；口令不会进入 stdout 或日志。

---

## 关于我们 · [宁梦未来](https://www.nmscholar.fun/)

`seu-cli` 来自初创团队 **[宁梦未来（nmscholar.fun）](https://www.nmscholar.fun/)** —— *由创造，抵达更远的可能，以 AI 连接知识、模型、算力与组织，让真实工作持续进化*。

如果你喜欢我们在 `seu-cli` 里坚持的「有依据、可控边界、人保留最终判断」的 Agent 工程理念，欢迎了解我们的四项核心产品与企业服务：

| 业务方向 | 核心能力 |
| --- | --- |
| **投标智能体** | 招标文件拆解、企业知识素材匹配、有依据的章节共创与人工审核闭环 |
| **模型中枢** | 海内外顶尖模型统一接口接入、团队统一额度分配、按人发钥与逐笔记账 |
| **本地算力** | 一体机按需选型，模型、应用与管理后台开箱即用，与云端模型统一纳管 |
| **AI 原生改造** | 从单点工具到组织级人机同工与知识复利，落地可持续进化的 AI 工作方式 |

> 访问官网了解更多与合作咨询：**[https://www.nmscholar.fun/](https://www.nmscholar.fun/)**

---

## 更多文档与参考

- [完整命令参数、状态码与本地构建手册](docs/reference.md) — 所有命令详细字段、边界说明、原生登录与会话与构建方式
- [Agent Skill 规范包](skill/seu-cli/SKILL.md) — 面向 AI Agent 的命令速查、状态码处理与隐私守则
- [校园业务系统探索记录](docs/exploration/README.md) — 工作台覆盖清单与已核验系统入口
- [GitHub Releases](https://github.com/xiaoan17/seu-cli/releases) · [npm `@anbc_17/seu-cli`](https://www.npmjs.com/package/@anbc_17/seu-cli)
- **相关参考**：
  - [YunfanGoForIt/seu-cli](https://github.com/YunfanGoForIt/seu-cli) — 面向东南大学 eHall 服务（课表、成绩、考试）的 Agent-Friendly CLI，提供 Cookie `fetch` 与浏览器 `bridge` 双后端思路
  - [SEU Wiki](https://seu.wiki)（[IF-Link-Tech-Team/seu-wiki-v2](https://github.com/IF-Link-Tech-Team/seu-wiki-v2)）— 东南大学校园信息聚合站与东大生存手册，提供通知聚合、开放 API、MCP 与 `llms.txt`

// 校园卡充值页：只探测、只预填。
// 边界（测试里有守卫）：不点提交按钮、不创建订单、不发起任何支付或圈存接口、不读会话票据。
// 跳转链：vcard-app 首页 → 点「充值」→ 建行 H5（app.xiaoyuan.ccb.com）#/cardrecharge。
const campusEntry = "https://vcard-app.seu.edu.cn/plat/shouyeUser";
const vcardOrigin = "https://vcard-app.seu.edu.cn";
const paymentHost = "app.xiaoyuan.ccb.com";
// 页面上的方式名随学校配置变化（电子钱包可能显示成「建行电子账户支付」），所以按候选名匹配。
const methodLabels = {
  wechat: ["微信支付"],
  alipay: ["支付宝支付"],
  bank: ["银行卡支付"],
  wallet: ["建行电子账户支付", "电子钱包支付", "钱包支付"],
  ecny: ["数字人民币支付", "建行数字人民币支付"],
};
// 微信优先：微信与支付宝在页面上都是跳 App 的小程序支付，只能在手机上完成，
// 所以本命令最多把页面打开、预填好，付款这一步留给本人。
const recommendedMethod = "wechat";
const paymentNote = "微信、支付宝在页面上是跳 App 的小程序支付：桌面浏览器会弹系统「要打开微信」弹窗，"
  + "自动化点不了，要本人确认；手机上在慧新E校 App 里可直接完成。本命令只打开并预填充值页，不创建订单、不扣款。";

function methodKey(label) {
  return Object.keys(methodLabels).find(key => methodLabels[key].includes(label)) ?? null;
}

// 页面状态：余额、单笔限额、可见的支付方式、金额输入框。全部按页面原值读。
const readPage = page => page.evaluate(() => {
  const text = document.body?.innerText ?? "";
  const balance = text.match(/校园卡余额\s*[：:]\s*[￥¥]\s*(\d+(?:\.\d{1,2})?)/)?.[1] ?? null;
  const limit = text.match(/单笔交易限额\s*(\d+)\s*元/)?.[1] ?? null;
  const methods = [...document.querySelectorAll(".item-border")].map((node, index) => ({
    index,
    label: node.innerText.trim().replace(/\s+/g, " "),
    selected: node.classList.contains("on"),
    visible: node.getClientRects().length > 0,
  }));
  const input = document.querySelector('input[placeholder="请输入金额"]');
  return { balance, limit, methods, amount: input ? input.value : null, ready: !!input };
});

// 首页上「充值」入口必须唯一且可见：多一个或少一个都不猜。
// 函数体自包含：page.evaluate 不传闭包，域名只能写在函数体里。
const tileReady = () => location.origin === "https://vcard-app.seu.edu.cn"
  && [...document.querySelectorAll("body *")].filter(node => node.getClientRects().length
    && node.childElementCount === 0 && node.textContent.trim() === "充值").length === 1;

// 建行充值页就绪：地址落在充值路由上，且金额输入框已经渲染出来。
const pageReady = () => location.hostname === "app.xiaoyuan.ccb.com"
  && /cardrecharge/.test(location.hash)
  && !!document.querySelector('input[placeholder="请输入金额"]');

// 余额与绑定卡是页面自己请求回来的：没回来之前余额是空的、银行卡支付也不显示，
// 所以读数前要等余额真的出现。
const balanceReady = () => /校园卡余额\s*[：:]\s*[￥¥]\s*\d/.test(document.body?.innerText ?? "");

// 页面上唯一可见、文本完全相同的叶子节点个数：入口必须唯一才点。
const exactTextCount = label => [...document.querySelectorAll("body *")].filter(node =>
  node.getClientRects().length && node.childElementCount === 0 && node.textContent.trim() === label).length;

// 登录页与「大厅」上都有按钮：未登录时先出现「请登录」，点进去才是「登录」。
const signInButtons = () => [...document.querySelectorAll("button")]
  .filter(button => button.getClientRects().length)
  .map(button => button.textContent.trim());

async function clickButton(page, label) {
  const present = await page.evaluate(name => [...document.querySelectorAll("button")]
    .some(button => button.getClientRects().length && button.textContent.trim() === name), label).catch(() => false);
  if (!present) return false;
  await page.click('loc=role:button[name="' + label + '"]', { label: "点击" + label }).catch(() => {});
  return true;
}

// 未登录时首页只显示「卡片圈存」：先进「全部应用」，那里有「请登录」，点进去再点「登录」。
// 「登录」页的地址是 vcard 自己的 /plat/login，页面上只有一个「统一身份认证」按钮。
async function signIn(page) {
  if (await page.evaluate(exactTextCount, "全部应用").catch(() => 0) === 1) {
    await page.click('text="全部应用"', { label: "打开全部应用" }).catch(() => {});
  }
  await page.waitForFunction(() => [...document.querySelectorAll("button")]
    .some(button => button.getClientRects().length && button.textContent.trim() === "请登录"),
  undefined, { timeout: 12000 }).catch(() => {});
  if (await clickButton(page, "请登录")) await page.waitForTimeout(1000);
  // 兜底：万一「全部应用」里没有「请登录」，直接去 vcard 自己的登录页。
  if (!(await page.evaluate(signInButtons).catch(() => []).then(list => list.includes("登录")))) {
    await open(page, vcardOrigin + "/plat/login");
  }
  await page.waitForFunction(() => [...document.querySelectorAll("button")]
    .some(button => button.getClientRects().length && button.textContent.trim() === "登录"),
  undefined, { timeout: 12000 }).catch(() => {});
  if (!(await clickButton(page, "登录"))) return false;
  await page.waitForTimeout(1500);
  if (await atLogin(page)) return "login_required";
  await open(page, campusEntry);
  return true;
}

async function reachRechargePage(page) {
  await open(page, campusEntry);
  let ready = false;
  for (let hop = 0; hop < 4; hop++) {
    if (await atLogin(page)) return { state: "login_required" };
    await page.waitForFunction(tileReady, undefined, { timeout: 12000 }).catch(() => {});
    if (await page.evaluate(tileReady).catch(() => false)) { ready = true; break; }
    if (hop === 3) break;
    const signedIn = await signIn(page);
    if (signedIn === "login_required") return { state: "login_required" };
    if (!signedIn) return { state: "entry_unavailable" };
  }
  if (!ready) return { state: "entry_unavailable" };
  let receipt = null;
  try {
    receipt = await page.click('text="充值"', { label: "打开校园卡充值" });
  } catch {
    return { state: "entry_unavailable" };
  }
  const target = page;
  await target.waitForFunction(pageReady, undefined, { timeout: 45000 }).catch(() => {});
  await target.waitForFunction(balanceReady, undefined, { timeout: 20000 }).catch(() => {});
  if (await atLogin(target)) return { state: "login_required" };
  return (await target.evaluate(pageReady).catch(() => false))
    ? { state: "ok", page: target }
    : { state: "page_unverified" };
}

// Native entry
async function run(first) {
  const opened = await reachRechargePage(first);
  if (opened.state !== "ok") {
    emit({ state: opened.state });
    return;
  }
  const page = opened.page;
  const view = await readPage(page);
  if (!view.ready || !view.balance) {
    emit({ state: "page_unverified" });
    return;
  }
  const methods = view.methods.filter(item => item.visible)
    .map(item => ({ ...item, key: methodKey(item.label) }));
  const base = {
    entry: campusEntry, payment_host: paymentHost,
    card_balance: { amount: view.balance, unit: "元" },
    per_transaction_limit: view.limit ? { amount: view.limit, unit: "元" } : null,
    methods: methods.map(item => ({
      key: item.key, label: item.label, selected: item.selected,
      recommended: item.key === recommendedMethod,
    })),
    recommended_method: recommendedMethod,
    // 页面只有在绑定了银行卡时才显示「银行卡支付」，所以它可见就等于已绑卡。
    bank_card_bound: methods.some(item => item.key === "bank"),
    order_created: false,
    payment_note: paymentNote,
  };
  if (input.command !== "open") {
    emit({ state: "ok", ...base });
    return;
  }
  const wanted = methodLabels[input.method] ?? [];
  const candidates = methods.filter(item => wanted.includes(item.label));
  if (candidates.length !== 1) {
    emit({ state: "method_unavailable", ...base, method: input.method });
    return;
  }
  const amount = input.amount === undefined || input.amount === null ? "" : String(input.amount);
  if (amount && view.limit && Number(amount) > Number(view.limit)) {
    emit({ state: "amount_over_limit", ...base, method: input.method, amount });
    return;
  }
  if (!candidates[0].selected) {
    await page.click("css=.item-border >> nth=" + candidates[0].index, { label: "选择支付方式" });
  }
  if (amount) await page.fill('input[placeholder="请输入金额"]', amount);
  const after = await readPage(page);
  const chosen = after.methods.filter(item => item.visible && item.selected);
  if (chosen.length !== 1 || !wanted.includes(chosen[0].label)) {
    emit({ state: "method_unverified", ...base, method: input.method, amount });
    return;
  }
  if (amount && Number(after.amount) !== Number(amount)) {
    emit({ state: "amount_unverified", ...base, method: input.method, amount });
    return;
  }
  // 页面交给本人：付款只能在手机上完成，这里不点提交按钮。
  emit({
    state: "page_ready", ...base, page: page.label, method: input.method,
    method_label: chosen[0].label, amount: after.amount || null,
  });
}

await run(page);

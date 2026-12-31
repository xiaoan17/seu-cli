
async function networkBalance(page) {
  await open(page, "https://selfservice.seu.edu.cn/Self/");
  await page.waitForFunction(() => [...document.querySelectorAll("dl > dd")]
    .some(node => ["账户余额", "Balance"].includes(node.textContent.trim())) || !!document.querySelector('input[type="password"]'),
    undefined, { timeout: 11000 }).catch(() => {});
  const amount = await page.evaluate(() => {
    if (location.origin !== "https://selfservice.seu.edu.cn" || location.pathname !== "/Self/dashboard") return null;
    const amounts = [...document.querySelectorAll("dl > dd")]
      .filter(label => ["账户余额", "Balance"].includes(label.textContent.trim()))
      .flatMap(label => label.parentElement.innerText.split("\n"))
      .map(line => line.trim().match(/^([+-]?\d{1,7}(?:\.\d{1,4})?)\s*(?:元|￥)$/)?.[1])
      .filter(Boolean);
    return amounts.length === 1 ? amounts[0] : null;
  }).catch(() => null);
  if (amount !== null) return { state: "ok", amount, unit: "元", source: "校园网用户自助服务系统" };
  return { state: await atLogin(page) ? "login_required" : "unavailable" };
}

async function run() {
  const lookup = await lookupTask("东南大学余额查询", "balance_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  const pages = await task.pages();
  const first = pages[0] ?? await task.adopt((await task.tabs())[0].page);
  const jobs = [];
  if (input.account !== "card") jobs.push(["network", networkBalance(first)]);
  if (input.account !== "network") {
    const portal = input.account === "card" ? first : pages[1] ?? await task.newPage();
    jobs.push(["card", cardBalance(task, portal)]);
  }
  const results = await Promise.allSettled(jobs.map(([,lookup]) => lookup));
  const accounts = Object.fromEntries(jobs.map(([key], i) => [
    key, results[i].status === "fulfilled" ? results[i].value : { state: "unavailable" },
  ]));
  const records = Object.values(accounts);
  let state = records.every(item => item.state === "ok") ? "ok" : "incomplete";
  if (records.some(item => item.state === "login_required")) {
    await task.handOff();
    state = "login_required";
  }
  emit({ state, space: task.spaceId, new_space: newSpace, accounts });
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space }); }

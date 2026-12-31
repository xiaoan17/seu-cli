const rechargeSpaceName = "东南大学校园卡充值";
async function run() {
  const lookup = await lookupTask(rechargeSpaceName, "recharge_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  const pages = await task.pages();
  const first = pages[0] ?? await task.adopt((await task.tabs())[0].page);
  const opened = await reachRechargePage(task, first);
  if (opened.state !== "ok") {
    if (opened.state === "login_required") await task.handOff();
    emit({ state: opened.state, space: task.spaceId, new_space: newSpace });
    return;
  }
  const page = opened.page;
  const view = await readPage(page);
  if (!view.ready || !view.balance) {
    emit({ state: "page_unverified", space: task.spaceId, new_space: newSpace });
    return;
  }
  const methods = view.methods.filter(item => item.visible)
    .map(item => ({ ...item, key: methodKey(item.label) }));
  const base = {
    space: task.spaceId, new_space: newSpace, entry: campusEntry, payment_host: paymentHost,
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
  await task.handOff();
  emit({
    state: "page_ready", ...base, page: page.label, method: input.method,
    method_label: chosen[0].label, amount: after.amount || null,
  });
}

try {
  await run();
} catch (error) {
  emit({ state: "browser_error", space: input.space, reason: error?.name ?? "error" });
}

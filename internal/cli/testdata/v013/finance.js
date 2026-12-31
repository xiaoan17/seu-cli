const financeSpace = "东南大学财务处缴费查询";
async function financePage(task, newSpace) {
  const tabs = await task.tabs();
  const serviceTabs = tabs.filter(tab => {
    try {
      const url = new URL(tab.url);
      return url.origin === financeOrigin || (url.protocol === "https:" && authHosts.includes(url.hostname));
    } catch {
      return false;
    }
  });
  const blank = tabs.length === 1 && tabs[0].url === "about:blank";
  const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
  let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
  if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
  if (!target) {
    return { state: "finance_tab_ambiguous", tabs: tabs.length, service_tabs: serviceTabs.length };
  }
  const page = target.label ? task.page(target.label) : await task.adopt(target.page);
  return { state: "ok", page };
}
async function run() {
  const command = input.command === "bills" || input.command === "invoices" ? input.command : null;
  if (!command) {
    emit({ state: "unknown_command", space: input.space ?? null, new_space: false });
    return;
  }
  const lookup = await lookupTask(financeSpace, "finance_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const picked = await financePage(task, newSpace);
    if (picked.state !== "ok") {
      emit({ command, ...picked, space: task.spaceId, new_space: newSpace });
      return;
    }
    const ready = await financeReady(picked.page);
    if (ready.state !== "ok") {
      if (ready.state === "login_required") await task.handOff();
      emit({ command, entry: financeEntry, ...ready, space: task.spaceId, new_space: newSpace });
      return;
    }
    const suspend = await picked.page.evaluate(financeSuspendView, {
      origin: financeOrigin, marker: financeSuspendMarker,
    }).catch(() => null);
    if (suspend?.origin_ok && suspend.suspended) {
      emit({
        command, entry: financeEntry, state: "service_suspended", basis: "page_marker",
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const options = {
      page: input.page ?? 1,
      pageSize: input.page_size ?? 5,
      search: input.search ?? "",
      from: input.from ?? null,
      to: input.to ?? null,
      today: input.today ?? null,
      dueDetail: input.due_detail === true,
    };
    const outcome = command === "bills"
      ? await financeBills(picked.page, options)
      : await financeInvoices(picked.page, options);
    if (outcome.state === "login_required") await task.handOff();
    emit({
      command,
      entry: financeEntry,
      token: { store: ready.view.store, source: financeStoreKey + "." + financeTokenField },
      ...outcome,
      space: task.spaceId,
      new_space: newSpace,
    });
  } catch {
    emit({ state: "browser_error", command, space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }

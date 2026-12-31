const reimburseSpace = "东南大学财务处综合信息查询";
async function reimbursePage(task, newSpace) {
  const tabs = await task.tabs();
  const serviceTabs = tabs.filter(tab => {
    try {
      const url = new URL(tab.url);
      return url.origin === reimburseOrigin || (url.protocol === "https:" && authHosts.includes(url.hostname));
    } catch {
      return false;
    }
  });
  const blank = tabs.length === 1 && tabs[0].url === "about:blank";
  const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
  let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
  if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
  if (!target) {
    return { state: "reimburse_tab_ambiguous", tabs: tabs.length, service_tabs: serviceTabs.length };
  }
  const page = target.label ? task.page(target.label) : await task.adopt(target.page);
  return { state: "ok", page };
}
async function run() {
  const command = input.command === "reimbursements" || input.command === "remuneration" || input.command === "projects"
    ? input.command
    : null;
  const viewKey = command === "reimbursements" && input.history === true ? "reimbursements_history" : command;
  const view = viewKey ? reimburseViews[viewKey] : null;
  if (!view) {
    emit({ state: "unknown_command", space: input.space ?? null, new_space: false });
    return;
  }
  // 跟随菜单的视图每次用独立的新空间：复用空间里平台自己的页签缓存会让页面打不开。
  const spaceName = view.menu_label ? reimburseSpace + "-" + Date.now().toString(36) : reimburseSpace;
  const lookup = await lookupTask(spaceName, "reimburse_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  const finishIfOwn = async () => {
    if (!view.menu_label || !newSpace) return;
    try { await task.finish({ keep: [] }); } catch {}
  };
  try {
    const picked = await reimbursePage(task, newSpace);
    if (picked.state !== "ok") {
      emit({ command, view: viewKey, ...picked, space: task.spaceId, new_space: newSpace });
      return;
    }
    const page = picked.page;
    const entered = await reimburseEnter(page);
    if (entered.state !== "ok") {
      if (entered.state === "login_required") await task.handOff();
      emit({ command, view: viewKey, entry: reimburseEntry, ...entered, space: task.spaceId, new_space: newSpace });
      return;
    }
    const switched = await page.evaluate(reimburseMenuSwitch, {
      menuFunction: reimburseMenuFunction, code: view.code,
    }).catch(() => null);
    if (!switched || switched.state !== "ok") {
      emit({
        command, view: viewKey, entry: reimburseEntry, menu_code: view.code,
        ...(switched ?? { state: "menu_switch_failed", reason: "evaluate_failed" }),
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const read = view.menu_label ? await reimburseFollow(page, view) : await reimburseRead(page, view.frame_path, view);
    if (read.state !== "ok") {
      if (read.state === "login_required") await task.handOff();
      emit({
        command, view: viewKey, entry: reimburseEntry, menu_code: view.code, ...read,
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const mismatch = reimburseRequestedMismatch(viewKey, read.controls ?? {}, {
      function: input["function"] ?? "", year: input.year ?? "",
    });
    if (mismatch) {
      emit({
        command, view: viewKey, entry: reimburseEntry, menu_code: view.code,
        frame: { state: "ok", path: read.frame_path, query_keys: read.frame_query_keys ?? [] },
        ...mismatch, space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    emit({
      command,
      view: viewKey,
      entry: reimburseEntry,
      menu_code: view.code,
      frame: { state: "ok", path: read.frame_path, query_keys: read.frame_query_keys ?? [], menu: read.menu ?? null },
      table: read.table,
      controls: read.controls ?? {},
      state: read.table.empty ? "no_records" : "ok",
      amount_unit: "unverified",
      pagination_semantics: "unverified",
      notes: reimburseNotes(viewKey),
      space: task.spaceId,
      new_space: newSpace,
    });
  } catch {
    emit({ state: "browser_error", command, space: task.spaceId, new_space: newSpace });
  } finally {
    await finishIfOwn();
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }

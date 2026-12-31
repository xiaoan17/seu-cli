const evaluationSpace = "东南大学本科评教查询";
async function evaluationPage(task, newSpace) {
  const tabs = await task.tabs();
  const serviceTabs = tabs.filter(tab => {
    try {
      const url = new URL(tab.url);
      return url.origin === evaluationOrigin || url.origin === evaluationPortalOrigin
        || (url.protocol === "https:" && authHosts.includes(url.hostname));
    } catch {
      return false;
    }
  });
  const blank = tabs.length === 1 && tabs[0].url === "about:blank";
  const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
  let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
  if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
  if (!target) {
    return { state: "evaluation_tab_ambiguous", tabs: tabs.length, service_tabs: serviceTabs.length };
  }
  const page = target.label ? task.page(target.label) : await task.adopt(target.page);
  return { state: "ok", page };
}
async function run() {
  const lookup = await lookupTask(evaluationSpace, "evaluation_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const picked = await evaluationPage(task, newSpace);
    if (picked.state !== "ok") {
      emit({ ...picked, space: task.spaceId, new_space: newSpace });
      return;
    }
    if (await open(picked.page, evaluationPortal)) {
      await task.handOff();
      emit({
        state: "login_required", service: evaluationService, entry: evaluationEntry,
        portal: evaluationPortal, space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    // 入口只能走门户签发的授权地址；深链会被应用直接挡回 403。
    const grant = await evaluationPortalEntry(picked.page);
    if (grant.state !== "ok") {
      emit({
        ...evaluationGrantDetail(grant), service: evaluationService, entry: evaluationEntry,
        portal: evaluationPortal, hint: evaluationHint(grant.state),
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const grantedUrl = grant.service_url;
    if (await open(picked.page, grantedUrl)) {
      await task.handOff();
      emit({
        state: "login_required", service: evaluationService, entry: evaluationEntry,
        portal: evaluationPortal, space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    await evaluationAppSettle(picked.page);
    const collected = await picked.page.evaluate(evaluationCollect, {
      origin: evaluationOrigin,
      endpoints: evaluationEndpoints,
      allowed: evaluationAllowedPaths,
      termSetting: evaluationTermSetting,
      termOrder: evaluationTermOrder,
      listFilters: evaluationListFilters,
      fields: evaluationFields,
    }).catch(() => null);
    if (!collected) {
      emit({
        state: "browser_error", entry: evaluationEntry,
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    if (collected.state !== "ok") {
      emit({
        ...collected, service: evaluationService, entry: evaluationEntry,
        hint: evaluationHint(collected.state),
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const groups = [
      ["server_time", collected.server_time],
      ["terms", collected.terms],
      ["counts.pending", collected.counts.pending],
      ["counts.history", collected.counts.history],
      ["counts.unread_feedback", collected.counts.unread_feedback],
      ["pending", collected.pending],
      ["history", collected.history],
    ];
    const failures = groups.map(([key, node]) => evaluationFailureOf(key, node)).filter(Boolean);
    const truncated = [collected.pending, collected.history].some(
      node => node.state === "ok" && typeof node.total_size === "number" && node.total_size > node.rows.length);
    const state = evaluationWorst(failures.map(failure => failure.state)) ?? (truncated ? "partial" : "ok");
    if (state === "login_required") await task.handOff();
    emit({
      state,
      service: evaluationService,
      entry: evaluationEntry,
      app: "wspjyyapp",
      module: "xspj",
      term: collected.term,
      server_time: collected.server_time,
      terms: collected.terms,
      counts: collected.counts,
      pending: collected.pending,
      history: collected.history,
      failures,
      truncated,
      pagination_semantics: "unverified",
      notes: evaluationNotes(),
      space: task.spaceId,
      new_space: newSpace,
    });
  } catch {
    emit({ state: "browser_error", entry: evaluationEntry, space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }

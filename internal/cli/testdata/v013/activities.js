const activitiesSpace = "东南大学第二课堂查询";
async function activitiesPage(task, newSpace) {
  const tabs = await task.tabs();
  const serviceTabs = tabs.filter(tab => {
    try {
      const url = new URL(tab.url);
      return url.origin === activitiesOrigin || (url.protocol === "https:" && authHosts.includes(url.hostname));
    } catch {
      return false;
    }
  });
  const blank = tabs.length === 1 && tabs[0].url === "about:blank";
  const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
  let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
  if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
  if (!target) {
    return { state: "activities_tab_ambiguous", tabs: tabs.length, service_tabs: serviceTabs.length };
  }
  const page = target.label ? task.page(target.label) : await task.adopt(target.page);
  return { state: "ok", page };
}
async function run() {
  const lookup = await lookupTask(activitiesSpace, "activities_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const picked = await activitiesPage(task, newSpace);
    if (picked.state !== "ok") {
      emit({ ...picked, space: task.spaceId, new_space: newSpace });
      return;
    }
    if (await open(picked.page, activitiesEntry)) {
      await task.handOff();
      emit({
        state: "login_required", entry: activitiesEntry,
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const collected = await activitiesCollectSettled(picked.page, {
      origin: activitiesOrigin,
      ctxPath: activitiesCtxPath,
      campusPath: activitiesCampusPath,
      targets: activitiesTargets,
      allowed: activitiesAllowedListPaths,
      limit: activitiesLimit,
      campusFields: activitiesCampusFields,
      hoursFields: activitiesHoursFields,
      hoursWithheld: activitiesHoursWithheld,
      notRegisteredMarker: activitiesNotRegisteredMarker,
    });
    if (!collected) {
      emit({
        state: "browser_error", entry: activitiesEntry,
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    if (collected.state !== "ok") {
      emit({
        ...collected, service: activitiesService, entry: activitiesEntry,
        hint: activitiesHint(collected.state),
        space: task.spaceId, new_space: newSpace,
      });
      return;
    }
    const groups = [collected.campus_activities, ...collected.lists];
    const failures = groups.map(activitiesFailureOf).filter(Boolean);
    const truncated = collected.lists.some(list => list.state === "ok" && list.count > list.rows.length);
    const state = activitiesWorst(failures.map(failure => failure.state)) ?? (truncated ? "partial" : "ok");
    if (state === "login_required") await task.handOff();
    emit({
      state,
      service: activitiesService,
      entry: activitiesEntry,
      ctx: collected.ctx,
      campus_activities: collected.campus_activities,
      lists: collected.lists,
      failures,
      truncated,
      amount_unit: "unverified",
      pagination_semantics: "unverified",
      notes: activitiesNotes(),
      space: task.spaceId,
      new_space: newSpace,
    });
  } catch {
    emit({ state: "browser_error", entry: activitiesEntry, space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }

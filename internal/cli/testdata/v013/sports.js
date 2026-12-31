const sportsSpace = "东南大学体育场馆预约";
async function run() {
  const lookup = await lookupTask(sportsSpace, "sports_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const pages = await task.pages();
    const page = pages[0] ?? await task.adopt((await task.tabs())[0].page);
    const request = {
      scope: input.scope ?? null,
      resource: input.resource ?? null,
      date: input.date ?? null,
      limit: typeof input.limit === "number" ? input.limit : null,
      offset: typeof input.offset === "number" ? input.offset : null,
    };
    if (request.scope !== "appointments" && request.scope !== "resources" && request.scope !== "slots") {
      emit({ state: "scope_unverified", space: task.spaceId, new_space: newSpace });
      return;
    }
    if (request.scope === "slots" && (!request.resource || !request.date)) {
      emit({ state: "request_unverified", space: task.spaceId, new_space: newSpace });
      return;
    }
    if (request.scope === "appointments" && (request.limit === null || request.offset === null)) {
      emit({ state: "request_unverified", space: task.spaceId, new_space: newSpace });
      return;
    }
    const outcome = await readSports(page, request);
    emit({ ...outcome, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }

async function readNetworkPage(page, spec) {
  const ready = spec.kind === "summary" ? summaryReady : tableReady;
  const view = spec.kind === "summary" ? summaryView : tableView;
  await open(page, spec.url);
  await page.waitForFunction(ready, spec, { timeout: 12000 }).catch(() => {});
  const data = await page.evaluate(view, spec).catch(() => null);
  if (!data) {
    if (await atLogin(page)) return { state: "login_required" };
    const where = await page.evaluate(() => ({ origin: location.origin, path: location.pathname })).catch(() => null);
    return { state: "page_unverified", origin: where?.origin ?? null, path: where?.path ?? null };
  }
  if (!data.ready) return { state: "unavailable" };
  return shapeNetwork(data, spec);
}

async function run() {
  const lookup = await lookupTask("东南大学校园网查询", "network_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const pages = await task.pages();
    const page = pages[0] ?? await task.adopt((await task.tabs())[0].page);
    const spec = networkSpecs[input.report];
    const result = spec ? await readNetworkPage(page, spec) : { state: "unknown_report" };
    if (result.state === "login_required") await task.handOff();
    emit({ report: input.report, ...result, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space }); }

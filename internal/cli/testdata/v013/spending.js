async function run() {
  const lookup = await lookupTask("东南大学校园卡流水", "spending_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const portal = (await task.pages())[0] ?? await task.adopt((await task.tabs())[0].page);
    const opened = await openCampusCard(task, portal);
    const result = opened.state === "ok" ? await readBilling(opened.page) : opened;
    if (result.state === "login_required") await task.handOff();
    emit({ ...result, space: task.spaceId, new_space: newSpace });
  } catch {
    emit({ state: "browser_error", space: task.spaceId, new_space: newSpace });
  }
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space }); }

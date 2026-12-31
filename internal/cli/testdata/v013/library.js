const loansSpace = "东南大学图书馆借阅";
const roomsSpace = "东南大学图书馆研修间";
async function libraryRun({ name, missingState, origins, url, tabState, read }) {
  const lookup = await lookupTask(name, missingState);
  if (!lookup) return;
  const { task, newSpace } = lookup;
  try {
    const tabs = await task.tabs();
    const serviceTabs = tabs.filter(tab => {
      try {
        return origins.includes(new URL(tab.url).origin);
      } catch {
        return false;
      }
    });
    const blank = tabs.length === 1 && tabs[0].url === "about:blank";
    // 新建空间的唯一初始标签是 chrome:，只在页面数也恰为 1 时接受。
    const fresh = newSpace && tabs.length === 1 && (await task.pages()).length === 1;
    // 只接手图书馆自己的标签，绝不碰用户空间里的其它页面。
    let target = serviceTabs.length === 1 ? serviceTabs[0] : null;
    if (!target && !serviceTabs.length && (blank || fresh)) target = tabs[0];
    if (!target) {
      emit({ state: tabState, space: task.spaceId });
      return;
    }
    const page = target.label ? task.page(target.label) : await task.adopt(target.page);
    if (!serviceTabs.length) await open(page, url);
    const outcome = await read(page);
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, new_space: newSpace, space: task.spaceId });
  } catch {
    emit({ state: "browser_error", space: task.spaceId });
  }
}

async function run() {
  if (input.kind === "rooms") {
    await libraryRun({
      name: roomsSpace, missingState: "rooms_space_missing",
      origins: [roomsOrigin, roomsAuthOrigin], url: input.url,
      tabState: "rooms_tab_ambiguous",
      read: page => input.area && input.date
        ? readRoomsOccupancy(page, input.campus, input.area, input.date)
        : readRooms(page, input.campus),
    });
    return;
  }
  await libraryRun({
    name: loansSpace, missingState: "loans_space_missing",
    origins: [loansOrigin, loansAuthOrigin], url: input.url,
    tabState: "loans_tab_ambiguous",
    read: page => readLoans(page),
  });
}
try { await run(); }
catch { emit({ state: "browser_error", space: input.space }); }

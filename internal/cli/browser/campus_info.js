
const calendarOrigin = "https://jwc.seu.edu.cn";
const calendarIndexPath = "/xl/list.htm";
const calendarIndex = calendarOrigin + calendarIndexPath;
// 年份入口只认这个完整标题，不做前缀或包含匹配。
const calendarYearTitle = /^东南大学(\d{4})-(\d{4})学年校历$/;
const calendarKinds = ["校历", "节假日", "上课时间"];

// 索引证据固定为 https://jwc.seu.edu.cn/xl/list.htm；其余一律拒绝且不回显地址。
// href 按当前页真实解析，不推导路径。函数体自包含（page.evaluate 不传闭包）。
function calendarIndexView() {
  if (location.origin !== "https://jwc.seu.edu.cn") return { state: "origin_unverified" };
  if (location.pathname !== "/xl/list.htm") return { state: "path_unverified" };
  const years = [];
  const seen = new Set();
  for (const node of document.querySelectorAll("a[title][href]")) {
    const name = node.getAttribute("title")?.trim() ?? "";
    const href = node.getAttribute("href");
    const match = name.match(/^东南大学(\d{4})-(\d{4})学年校历$/);
    if (!match || !href) continue;
    let url;
    try { url = new URL(href, location.href); } catch { continue; }
    if (url.origin !== "https://jwc.seu.edu.cn") continue;
    url.hash = "";
    const key = name + "\n" + url.href;
    if (seen.has(key)) continue;
    seen.add(key);
    years.push({ year: match[1] + "-" + match[2], title: name, url: url.href });
  }
  return { title: document.title?.trim() ?? "", url: location.href, years };
}

// 只保留有名称、属校历/节假日/上课时间、且落在同源 /_upload/ 的 jpg/png/pdf 附件；
// 不读图、不推断任何日期。函数体自包含（page.evaluate 不传闭包）。
function calendarPageView() {
  if (location.origin !== "https://jwc.seu.edu.cn") return { state: "origin_unverified" };
  const kinds = ["校历", "节假日", "上课时间"];
  const attachments = [];
  const seen = new Set();
  for (const node of document.querySelectorAll("a[title][href]")) {
    const name = node.getAttribute("title")?.trim() ?? "";
    const href = node.getAttribute("href");
    const kind = kinds.find(word => name.includes(word));
    if (!name || !href || !kind) continue;
    let url;
    try { url = new URL(href, location.href); } catch { continue; }
    if (url.origin !== "https://jwc.seu.edu.cn") continue;
    if (!url.pathname.includes("/_upload/")) continue;
    if (!/\.(jpg|png|pdf)$/i.test(url.pathname)) continue;
    url.hash = "";
    const key = name + "\n" + url.href;
    if (seen.has(key)) continue;
    seen.add(key);
    attachments.push({ name, url: url.href, kind });
  }
  return { title: document.title?.trim() ?? "", url: location.href, attachments };
}

async function readCalendar(page, year) {
  await open(page, calendarIndex);
  const index = await page.evaluate(calendarIndexView).catch(() => null);
  if (!index) return { state: "page_unverified" };
  if (index.state) return index;
  if (year) {
    const matches = index.years.filter(entry => entry.year === year);
    if (matches.length !== 1) {
      return { state: "year_not_found", year, available: index.years.map(entry => entry.year) };
    }
    await open(page, matches[0].url);
  }
  const view = await page.evaluate(calendarPageView).catch(() => null);
  if (!view) return { state: "page_unverified" };
  if (view.state) return view;
  const found = view.title.match(/(\d{4})-(\d{4})/);
  if (!found) return { state: "title_unverified", title: view.title, source: view.url };
  if (year && found[1] + "-" + found[2] !== year) {
    return { state: "title_unverified", title: view.title, source: view.url };
  }
  const result = {
    title: view.title,
    year: found[1] + "-" + found[2],
    source: view.url,
    attachments: view.attachments,
  };
  // 页面可核验但没有可读附件时明说，不当作成功结果。
  return view.attachments.length ? { state: "ok", ...result } : { state: "attachments_missing", ...result };
}

// Native entry
emit(await readCalendar(page, input.year ?? null));

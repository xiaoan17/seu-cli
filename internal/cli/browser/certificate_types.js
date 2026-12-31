// 研究生证明打印申请。打开类型弹窗和下拉框，只读取当前账号可选的证明类型。
const certificateOrigin = "https://ehall.seu.edu.cn";
const certificatePath = "/gsapp/sys/wdzmdysqapp/*default/index.do";
const certificateApply = "#dysq";
const certificateCombobox = '.super-type[role="combobox"]';

function certificateView(spec) {
  if (location.origin !== spec.origin || location.pathname.replace(/%2a/ig, "*") !== spec.path) {
    return { state: "certificate_unverified", reason: "unexpected_page" };
  }
  const visible = node => node.getClientRects().length > 0;
  const text = node => (node.innerText || "").trim();
  const headings = [...document.querySelectorAll("h2")].filter(visible);
  const apply = [...document.querySelectorAll(spec.apply)].filter(visible);
  if (!headings.some(node => text(node) === "证明打印申请") || apply.length !== 1 || text(apply[0]) !== "申请证明") {
    return { state: "certificate_unverified", reason: "application_view_missing" };
  }
  if (!headings.some(node => text(node) === "选择证明类型")) return { state: "application_view" };
  const boxes = [...document.querySelectorAll(spec.combobox)].filter(visible);
  const box = boxes.length === 1 ? boxes[0] : null;
  if (!box) return { state: "certificate_unverified", reason: "type_control_missing" };
  const group = box.closest(".bh-form-group");
  if (!group || ![...group.querySelectorAll("label")].some(node => visible(node) && text(node) === "证明类型：")) {
    return { state: "certificate_unverified", reason: "type_label_missing" };
  }
  if (box.getAttribute("aria-expanded") !== "true") return { state: "type_dialog" };
  const listID = box.getAttribute("aria-owns");
  const list = listID && document.getElementById(listID);
  const menus = [...list?.querySelectorAll('[role="listbox"]') ?? []].filter(visible);
  if (menus.length !== 1) return { state: "certificate_unverified", reason: "type_list_missing" };
  const options = [...menus[0].querySelectorAll('[role="option"]')].filter(visible).map(text);
  if (!options.length || options.length > 30 || new Set(options).size !== options.length || options.some(value => !value || value.length > 60)) {
    return { state: "certificate_unverified", reason: "type_options_unverified" };
  }
  return { state: "ok", types: options };
}

async function waitCertificateView(page, accepted) {
  const spec = { origin: certificateOrigin, path: certificatePath, apply: certificateApply, combobox: certificateCombobox };
  const deadline = Date.now() + 7500;
  let last = { state: "certificate_unverified", reason: "view_unavailable" };
  do {
    last = await page.evaluate(certificateView, spec).catch(() => last);
    if (accepted.includes(last.state)) return last;
    await new Promise(resolve => setTimeout(resolve, 250));
  } while (Date.now() < deadline);
  return last.state === "certificate_unverified" ? last : { state: "certificate_unverified", reason: "view_not_ready" };
}

function isCertificateEntry(url) {
  return url.origin === certificateOrigin && url.pathname.replace(/%2a/ig, "*") === certificatePath;
}

async function readCertificateTypes(page, currentURL) {
  if (await atLogin(page)) return { state: "login_required" };
  if (!isCertificateEntry(new URL(currentURL))) await open(page, certificateOrigin + certificatePath);
  if (await atLogin(page)) return { state: "login_required" };
  let view = await waitCertificateView(page, ["application_view", "type_dialog", "ok"]);
  if (view.state === "application_view") {
    await page.click(certificateApply, { label: "打开证明类型选择" });
    view = await waitCertificateView(page, ["type_dialog", "ok"]);
  }
  if (view.state === "type_dialog") {
    await page.click(certificateCombobox, { label: "查看可选证明类型" });
    view = await waitCertificateView(page, ["ok"]);
  }
  return view;
}

// Native entry
const outcome = await readCertificateTypes(page, "about:blank");
if (outcome.state === "certificate_unverified" && await atLogin(page)) outcome.state = "login_required";
emit(outcome);

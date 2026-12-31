// Runs only in the offline controller, never in a campus page. The Go side
// pulls one request at a time. Page results are values, never executable code.
(() => {
  let pending, waiting;
  const queue = [];
  function send(message) {
    if (!waiting) return queue.push(message);
    const resolve = waiting;
    waiting = null;
    resolve(message);
  }
  const call = (op, value) => new Promise((resolve, reject) => {
    if (pending) return reject(new Error("concurrent operation"));
    pending = {resolve, reject};
    send({op, value});
  });
  globalThis.nextRequest = () => queue.length ? queue.shift() : new Promise(resolve => { waiting = resolve; });
  globalThis.respond = (ok, value) => {
    const current = pending;
    pending = null;
    if (ok) current.resolve(value);
    else current.reject(new Error("page unavailable"));
  };
  const delay = ms => new Promise(resolve => setTimeout(resolve, ms));
  async function evaluate(fn, arg) {
    return call("eval", "(" + Function.prototype.toString.call(fn) + ")(" +
      (arg === undefined ? "undefined" : JSON.stringify(arg)) + ")");
  }
  async function until(fn, timeout) {
    const end = Date.now() + timeout;
    do {
      const value = await fn().catch(() => null);
      if (value) return value;
      await delay(120);
    } while (Date.now() < end);
    throw new Error("not ready");
  }
  // Site readers have already identified their target. Refuse ambiguous
  // matches and never synthesize a form submit or a click on the default action.
  function interact({selector, kind, value}) {
    if (kind === "fill" || kind === "press") {
      // Recheck at the actual edit, even if the page changed since the probe.
      const repair = location.origin === "https://jsjb.seu.edu.cn"
        && location.pathname === "/h5/pages/repair/addRepair/AddRepair"
        && new URLSearchParams(location.search).get("subjectType") === "zwc";
      const recharge = location.origin === "https://app.xiaoyuan.ccb.com"
        && /cardrecharge/.test(location.hash) && selector === 'input[placeholder="请输入金额"]';
      const rooms = location.origin === "https://libic.seu.edu.cn" && selector === "css=.el-date-editor input";
      if (!repair && !recharge && !rooms) return false;
    }
    const docs = [document];
    for (const f of document.querySelectorAll("iframe")) {
      try { if (f.contentDocument) docs.push(f.contentDocument); } catch {}
    }
    let css = selector.replace(/^css=/, "");
    let exact = null;
    const nth = css.match(/ >> nth=(\d+)$/);
    if (nth) css = css.slice(0, nth.index);
    const suffix = css.match(/:text-is\((".+")\)$/);
    const button = css.match(/^loc=role:button\[name=(".+")\]$/);
    if (suffix) { exact = JSON.parse(suffix[1]); css = css.slice(0, suffix.index); }
    else if (button) { exact = JSON.parse(button[1]); css = "button"; }
    else if (css.startsWith("text=")) { exact = JSON.parse(css.slice(5)); css = "body *"; }
    const visible = node => !!node.getClientRects().length && !node.disabled;
    let matches = docs.flatMap(doc => [...doc.querySelectorAll(css)]);
    if (nth) matches = matches.slice(+nth[1], +nth[1] + 1);
    matches = matches.filter(visible);
    if (exact !== null) {
      matches = matches.filter(node => node.textContent.trim() === exact);
      matches = matches.filter(node => !matches.some(other => node !== other && node.contains(other)));
    }
    if (matches.length !== 1) return false;
    const node = matches[0];
    if (kind === "visible") return true;
    if (kind === "click") {
      const submitter = node.closest("button,input");
      if (submitter?.form && ["submit", "image", "reset"].includes(submitter.type)) return false;
      node.click();
      return true;
    }
    if (!node.matches("textarea,input") || node.type === "password") return false;
    const win = node.ownerDocument.defaultView;
    node.focus();
    if (kind === "fill") {
      const proto = node.matches("textarea") ? win.HTMLTextAreaElement.prototype : win.HTMLInputElement.prototype;
      Object.getOwnPropertyDescriptor(proto, "value").set.call(node, value);
      for (const event of ["input", "change"]) node.dispatchEvent(new win.Event(event, {bubbles: true}));
    } else if (kind === "press" && value === "Enter") {
      for (const type of ["keydown","keyup"]) node.dispatchEvent(new win.KeyboardEvent(type,
        {key: "Enter", code: "Enter", keyCode: 13, bubbles: true, cancelable: true}));
    } else return false;
    return true;
  }
  async function act(kind, selector, value) {
    if (!await evaluate(interact, {selector, kind, value})) throw new Error("control unavailable");
    await delay(100);
  }
  const page = {
    label: "native",
    goto: url => call("goto", url),
    reload: () => call("reload"),
    evaluate,
    waitForFunction: (fn, arg, options) => until(() => evaluate(fn, arg), options?.timeout ?? 12000),
    waitForSelector: (selector, options) => until(() => evaluate(interact, {selector,kind:"visible"}), options?.timeout ?? 6000),
    waitForTimeout: delay,
    click: selector => act("click", selector),
    fill: (selector, value) => act("fill", selector, value),
    press: (selector, key) => act("press", selector, key),
  };
  const complete = value => send({op:"result",value});
  async function execute(input) {
    // EMBEDDED_PROGRAM
  }
  execute(/*INPUT*/).catch(() => complete({state:"browser_error"}));
  return true;
})()

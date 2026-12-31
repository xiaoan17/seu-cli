const certificateSpace = "东南大学研究生证明类型";
async function runCertificateTypes() {
  const lookup = await lookupTask(certificateSpace, "certificate_space_missing");
  if (!lookup) return;
  const { task, newSpace } = lookup;
  const receipt = { space: task.spaceId, new_space: newSpace };
  try {
    const tabs = await task.tabs();
    const candidates = tabs.filter(tab => {
      try {
        const url = new URL(tab.url);
        return isCertificateEntry(url) || (url.protocol === "https:" && authHosts.includes(url.hostname));
      } catch { return false; }
    });
    const target = candidates.length === 1 ? candidates[0]
      : !candidates.length && tabs.length === 1 && (newSpace || tabs[0].url === "about:blank") ? tabs[0] : null;
    if (!target) {
      emit({ state: "certificate_tab_ambiguous", ...receipt });
      return;
    }
    const page = target.label ? task.page(target.label) : await task.adopt(target.page);
    const outcome = await readCertificateTypes(page, target.url);
    if (outcome.state === "certificate_unverified" && await atLogin(page)) outcome.state = "login_required";
    if (outcome.state === "login_required") await task.handOff();
    emit({ ...outcome, ...receipt });
  } catch {
    emit({ state: "browser_error", ...receipt });
  }
}

try { await runCertificateTypes(); }
catch { emit({ state: "browser_error", space: input.space ?? null, new_space: false }); }

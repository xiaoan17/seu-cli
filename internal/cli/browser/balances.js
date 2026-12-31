async function cardBalance(portal) {
  const opened = await openCampusCard(portal);
  if (opened.state !== "ok") return opened;
  const { page } = opened;
  const amount = await page.evaluate(() => {
    if (location.origin !== "https://vcard-app.seu.edu.cn" || location.pathname !== "/campus-card-pc/campusCard") return null;
    const amounts = document.body.innerText.split("\n")
      .map(line => line.trim().match(/^账户余额\s*[：:]\s*[￥¥]\s*([+-]?\d{1,7}(?:\.\d{1,4})?)$/)?.[1])
      .filter(Boolean);
    return amounts.length === 1 ? amounts[0] : null;
  }).catch(() => null);
  if (amount !== null) return { state: "ok", amount, unit: "元", source: "校园卡服务" };
  return { state: await atLogin(page) ? "login_required" : "unavailable" };
}

// Native entry
const card = await cardBalance(page);
emit({state: card.state === "ok" || card.state === "login_required" ? card.state : "incomplete", accounts:{card}});

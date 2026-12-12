import { byId, day, el, shortDate } from "./dom.js";
import { timing } from "./rules.js";

// The server returns firing dates, not each exchange's trading calendar.
// Space the markers by calendar time and list the exact dates alongside.
export function historyView(box, symbols, alerts) {
  const count = alerts.length;
  box.replaceChildren(el("strong", "", "Last 30 trading days"), document.createTextNode(
    count ? " · Would have fired " + count + (count === 1 ? " time" : " times") : " · No alerts"));
  if (!count) return;
  const end = day(new Date().toISOString()).getTime();
  const start = Math.min(end - 29 * 86400000, ...alerts.map(a => +day(a.triggered_at)));
  for (const symbol of symbols) {
    const dates = alerts.filter(a => a.symbol === symbol).map(a => day(a.triggered_at)).sort((a,b) => a-b);
    const line = el("div", "history-line");
    const strip = el("span", "timeline");
    strip.setAttribute("aria-hidden", "true");
    for (const date of dates) {
      const tick = el("i");
      tick.style.left = Math.min(100, 100 * (date - start) / (end - start)) + "%";
      tick.title = shortDate(date);
      strip.append(tick);
    }
    line.append(el("b", "", symbol), strip, el("span", "", dates.map(shortDate).join(", ") || "No alerts"));
    box.append(line);
  }
}

export function liveHint(node) {
  const mode = timing(node);
  if (mode === "news") return "News alerts start now. No past results.";
  if (mode === "intraday") return "Intraday alerts start now. No past results.";
  return "";
}

export function previewer(api, invalid) {
  let timer, pending;
  const box = byId("preview");
  return (rule, node) => {
    clearTimeout(timer);
    pending?.abort();
    box.textContent = "";
    if (!rule.symbols.length) return;
    if (timing(node) === "mixed") {
      invalid("condition: Use separate rules for intraday and daily data.");
      return;
    }
    const hint = liveHint(node);
    if (hint) { box.textContent = hint; return; }
    if (!api.user()) {
      box.textContent = "Enter your name above to preview the last 30 trading days.";
      return;
    }
    box.textContent = "Checking the last 30 trading days…";
    timer = setTimeout(async () => {
      const request = pending = new AbortController();
      try {
        const result = await api.mine("/backtest?days=30", { body: rule, signal: request.signal });
        if (!request.signal.aborted) historyView(box, rule.symbols, result.alerts ?? []);
      } catch (e) {
        if (request.signal.aborted) return;
        if (e.status === 400) {
          box.textContent = "";
          invalid(e.message);
        } else box.textContent = "History unavailable. You can still save.";
      }
    }, 500);
  };
}

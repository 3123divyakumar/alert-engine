export const byId = id => document.getElementById(id);

export function el(tag, cls, text) {
  const node = document.createElement(tag);
  if (cls) node.className = cls;
  if (text != null) node.textContent = text;
  return node;
}

export function button(text, click, label) {
  const b = el("button", "", text);
  b.type = "button";
  if (label) b.setAttribute("aria-label", label);
  b.onclick = click;
  return b;
}

export function message(text, action, label = "Undo") {
  const box = el("div", "message", text);
  const timer = setTimeout(() => box.remove(), action ? 8000 : 4500);
  if (action) box.append(button(label, async event => {
    clearTimeout(timer);
    event.target.disabled = true;
    try { await action(); }
    catch (error) { message(error.message); }
    box.remove();
  }));
  byId("messages").append(box);
}

const numbers = new Intl.NumberFormat(undefined, { maximumSignificantDigits: 9 });
export const number = n => n == null ? "—" : numbers.format(n);
export const dateOnly = stamp => /^\d{4}-\d{2}-\d{2}$/.test(stamp);
export const day = stamp => new Date(stamp.slice(0, 10) + "T12:00:00");
export const shortDate = date => date.toLocaleDateString("en-GB", { day: "numeric", month: "short" });

export function time(stamp, daily = false, withDate = false) {
  const only = daily || dateOnly(stamp);
  const date = only ? day(stamp) : new Date(stamp);
  const clock = only ? "" : date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  const node = el("time", "", [only || withDate ? shortDate(date) : "", clock].filter(Boolean).join(" "));
  node.dateTime = stamp;
  node.title = dateOnly(stamp) ? stamp : new Date(stamp).toUTCString();
  return node;
}

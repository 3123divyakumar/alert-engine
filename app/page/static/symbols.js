import { el, byId, button } from "./dom.js";

export function symbolPicker(search, changed) {
  const input = byId("ticker"), list = byId("matches"), tokens = byId("tokens");
  let symbols = [], current = -1, timer, pending;

  function render() {
    tokens.replaceChildren(...symbols.map((symbol, i) => {
      const token = el("span", "token");
      token.dataset.path = "symbols[" + i + "]";
      token.append(button(symbol + " ×", () => {
        symbols.splice(i, 1);
        render();
        input.focus();
        changed();
      }, "Remove " + symbol));
      return token;
    }));
  }

  function close() {
    clearTimeout(timer);
    pending?.abort();
    current = -1;
    input.removeAttribute("aria-activedescendant");
    input.setAttribute("aria-expanded", "false");
    list.hidden = true;
    list.replaceChildren();
  }

  function add(text) {
    close();
    input.value = "";
    const before = symbols.length;
    for (let s of text.trim().split(/[\s,]+/)) {
      if (!s.startsWith("EVAL:")) s = s.toUpperCase();
      if (s && !symbols.includes(s)) symbols.push(s);
    }
    if (symbols.length !== before) {
      render();
      changed();
    }
  }

  function show(results) {
    for (const item of results) {
      const row = el("div", "match");
      row.id = "match-" + list.children.length;
      row.setAttribute("role", "option");
      row.dataset.symbol = item.symbol;
      row.append(el("b", "", item.symbol), el("span", "", item.name), el("small", "", item.exchange));
      row.onpointerdown = e => e.preventDefault();
      row.onclick = () => { add(item.symbol); input.focus(); };
      list.append(row);
    }
    list.hidden = !list.children.length;
    input.setAttribute("aria-expanded", String(!list.hidden));
  }

  input.oninput = () => {
    close();
    const q = input.value.trim();
    if (!q) return;
    if (/[,\s]/.test(input.value)) return add(q);
    timer = setTimeout(async () => {
      const request = pending = new AbortController();
      try {
        const { symbols: results } = await search(q, request.signal);
        if (!request.signal.aborted) show(results ?? []);
      } catch { /* Free text still works without the search service. */ }
    }, 180);
  };

  input.onkeydown = e => {
    const rows = [...list.children];
    if (e.key === "Escape") { input.value = ""; close(); }
    if (e.key === "Backspace" && !input.value && symbols.length) {
      symbols.pop();
      render();
      changed();
    }
    if (e.key === "Enter") {
      e.preventDefault();
      add(rows[current]?.dataset.symbol ?? input.value);
    }
    if (rows.length && ["ArrowDown", "ArrowUp"].includes(e.key)) {
      e.preventDefault();
      current = e.key === "ArrowDown" ? (current + 1) % rows.length : (current < 1 ? rows.length : current) - 1;
      rows.forEach((row, i) => row.setAttribute("aria-selected", String(i === current)));
      input.setAttribute("aria-activedescendant", rows[current].id);
      rows[current].scrollIntoView({ block: "nearest" });
    }
  };
  input.onblur = () => add(input.value);

  return {
    get: () => [...symbols],
    set(values) {
      close();
      input.value = "";
      symbols = [...values];
      render();
    }
  };
}

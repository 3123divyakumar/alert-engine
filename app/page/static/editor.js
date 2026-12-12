import { byId, button, el } from "./dom.js";
import { operator, isNews, joinWord, errorTarget } from "./rules.js";
import { operand, piece, select } from "./pickers.js";

export function clearErrors() {
  const form = byId("draft");
  form.querySelectorAll(".error").forEach(e => e.remove());
  form.querySelectorAll("[aria-invalid]").forEach(e => {
    e.removeAttribute("aria-invalid");
    e.removeAttribute("aria-describedby");
  });
  byId("problem").textContent = "";
}

export function markError(message, focus = false) {
  clearErrors();
  const paths = new Map([...byId("draft").querySelectorAll("[data-path]")].map(e => [e.dataset.path, e]));
  const { path, reason } = errorTarget(message, paths);
  const box = paths.get(path);
  if (!box) {
    byId("problem").textContent = reason;
    return;
  }
  const text = el("span", "error", reason);
  text.id = "validation";
  text.role = "alert";
  box.append(text);
  const control = path === "symbols" ? byId("ticker") : box.querySelector("select,input,button");
  if (control) {
    control.setAttribute("aria-invalid", "true");
    control.setAttribute("aria-describedby", text.id);
    const details = control.closest("details");
    if (details) details.open = true;
    if (focus) control.focus();
  }
}

export function renderEditor(root, catalog, update, newPart, focusPath) {
  const container = byId("condition");
  const rebuild = path => {
    renderEditor(root, catalog, update, newPart, path);
    update();
  };

  function comparison(node, path) {
    const row = el("div", "comparison");
    row.append(operand(node, "left", path + ".left", catalog, update, rebuild));
    if (!isNews(node)) {
      const ops = catalog.operators.map(o => [o.name, operator(o.name), o.doc]);
      row.append(piece(path + ".op", select("Comparison", ops, node.op, op => {
        node.op = op;
        update();
      })), operand(node, "right", path + ".right", catalog, update, rebuild));
    }
    return row;
  }

  function actions(node, path, replace) {
    const bar = el("div", "add");
    function append(join, child) {
      if (node.join === join) node.parts.push(child);
      else {
        const group = { join, parts: [{ ...node }, child] };
        replace(group);
        node = group;
      }
      rebuild(path + "." + join + "[" + (node.parts.length - 1) + "]");
    }
    for (const join of ["all", "any"]) {
      const label = joinWord(join);
      bar.append(button("+ " + label, () => append(join, newPart()), "Add condition with " + label));
    }
    const join = node.join ?? "all";
    bar.append(button("+ group", () => {
      const below = newPart();
      below.op = "crosses_below";
      below.right.value = Number((below.right.value * 0.98).toPrecision(5));
      append(join, { join: join === "all" ? "any" : "all", parts: [newPart(), below] });
    }, "Add a group with " + joinWord(join)));
    return bar;
  }

  function branch(node, path, replace, depth) {
    if (!node.parts) {
      const row = comparison(node, path);
      row.dataset.path = path;
      if (!depth) row.append(actions(node, path, replace));
      return row;
    }
    const group = el("div", "group" + (depth > 3 ? " deep" : ""));
    group.dataset.path = path;
    const items = el("div", "terms");
    items.dataset.path = path + "." + node.join;
    node.parts.forEach((child, index) => {
      if (index) {
        const join = select("Join all conditions in this group", [["all", "and"], ["any", "or"]], node.join, value => {
          node.join = value;
          rebuild(path);
        });
        join.className = "join";
        items.append(join);
      }
      const row = el("div", "term");
      const childPath = items.dataset.path + "[" + index + "]";
      row.append(branch(child, childPath, next => { node.parts[index] = next; }, depth + 1));
      if (node.parts.length > 1) row.append(button("×", () => {
        node.parts.splice(index, 1);
        if (node.parts.length === 1) replace(node.parts[0]);
        rebuild(path);
      }, "Remove condition " + (index + 1)));
      items.append(row);
    });
    group.append(items, actions(node, path, replace));
    return group;
  }

  container.replaceChildren(branch(root, "condition", next => {
    for (const k of Object.keys(root)) delete root[k];
    Object.assign(root, next);
  }, 0));
  if (focusPath) {
    const target = [...container.querySelectorAll("[data-path]")].find(e => e.dataset.path === focusPath);
    const control = (target ?? container).querySelector("select,input");
    control?.focus();
    if (control?.tagName === "INPUT") control.select();
  }
}

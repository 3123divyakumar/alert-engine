// The cursor is inclusive. Keep the server's full timestamp precision even
// when several alerts arrive during the same millisecond.
export function mergeAlerts(known, batch) {
  const fresh = [];
  for (const alert of batch) {
    if (known.has(alert.alert_id)) continue;
    known.set(alert.alert_id, alert);
    fresh.push(alert);
  }
  return fresh.reverse();
}

export function shortValues(values) {
  return Object.entries(values ?? {}).map(([key, value]) => {
    const name = key.split("(")[0];
    const period = key.match(/time_period=(\d+)/)?.[1];
    const line = key.split(").")[1];
    let label = name === "price" ? "Price" : (line || name.split(".").at(-1)).replaceAll("_", " ").toUpperCase();
    if (period) label += " " + period;
    const text = typeof value === "number" ? Number(value.toPrecision(8)) : value;
    return label + " " + text;
  }).join(" · ");
}

// Each poll has a single request slot. A refresh during that request queues
// one follow-up. A hidden tab cancels reads and resumes from its last cursor.
export function poll(ms, read, onError) {
  let timer, active, again = false;
  async function refresh() {
    clearTimeout(timer);
    if (document.hidden) return;
    if (active) { again = true; return; }
    const request = active = new AbortController();
    try {
      await read(request.signal);
    } catch (error) {
      if (!request.signal.aborted) onError(error);
    } finally {
      active = null;
      if (!document.hidden) timer = setTimeout(refresh, again ? 0 : ms);
      again = false;
    }
  }
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) return refresh();
    clearTimeout(timer);
    active?.abort();
  });
  refresh();
  return refresh;
}

export function client(user) {
  async function get(url, { body, method, signal } = {}) {
    const timeout = AbortSignal.timeout(url.includes("backtest") ? 30000 : 12000);
    let response;
    try {
      response = await fetch(url, {
        method: method ?? (body ? "POST" : "GET"),
        cache: "no-store",
        signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
        headers: body ? { "Content-Type": "application/json" } : {},
        body: body ? JSON.stringify(body) : undefined
      });
    } catch (e) {
      if (signal?.aborted) throw e;
      throw new Error(timeout.aborted ? "Request timed out. Check again." : "Offline. Check your connection.");
    }
    if (response.status === 204) return;
    const data = await response.json().catch(() => null);
    if (!response.ok || !data) {
      const error = new Error(data?.error || "Service unavailable. Try again shortly.");
      error.status = response.status;
      throw error;
    }
    return data;
  }
  return { get, user, mine: (path, options) => get("/users/" + encodeURIComponent(user()) + path, options) };
}

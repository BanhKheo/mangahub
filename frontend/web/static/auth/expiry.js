import { toast } from "../ui/toast.js";

const WARN_BEFORE = 5 * 60 * 1000; // F-3: warn five minutes before the end
const MAX_TIMER = 2 ** 31 - 1;      // setTimeout's limit (about 24.8 days)

// tokenExpiry reads the expiry (ms) from a JWT's payload, or 0. The server
// still checks the token; this only decides when to warn.
export function tokenExpiry(token) {
  try {
    const part = token.split(".")[1].replace(/-/g, "+").replace(/_/g, "/");
    const exp = JSON.parse(atob(part)).exp;
    return Number.isFinite(exp) ? exp * 1000 : 0;
  } catch { return 0; }
}

// bindExpiryWarning shows "Stay signed in" five minutes before the session
// token expires (F-3, and WCAG 2.2.1: a time limit can be extended). The
// toast stays until the token runs out. Renewing calls /auth/refresh and
// hands the new session to onRenew. Call schedule() after every login,
// renewal and logout.
export function bindExpiryWarning({ session, auth, onRenew }) {
  let timer = 0;
  let dismiss = null;

  function schedule() {
    clearTimeout(timer);
    dismiss?.();
    dismiss = null;
    const exp = session.token ? tokenExpiry(session.token) : 0;
    if (!exp) return;
    timer = setTimeout(warn, Math.min(MAX_TIMER, Math.max(0, exp - WARN_BEFORE - Date.now())));
  }

  function warn() {
    const exp = session.token ? tokenExpiry(session.token) : 0;
    const left = exp - Date.now();
    if (left <= 0) return; // already gone: the next request asks to sign in
    const minutes = Math.max(1, Math.round(left / 60000));
    dismiss = toast("Your session ends in " + minutes + (minutes === 1 ? " minute." : " minutes."), "", {
      action: { label: "Stay signed in", run: renew },
      duration: left,
    });
  }

  async function renew() {
    try {
      const result = await auth.refresh();
      onRenew(result);
      toast("You stay signed in.");
    } catch (err) {
      toast(err.message, "error");
    }
  }

  return { schedule };
}

import {t} from "./i18n.js";

export const $ = id => document.getElementById(id);
// Shared modules can outlive a release. Compare the server's release with
// the entry point loaded by this document, even when ui.js was cached.
const entry = document.querySelector('script[src$="/app.js"]');
const clientRoot = new URL("./",entry?.src || import.meta.url);
// The HTML already knows each icon's content URL. Capture it before
// the results screen can replace the original trophy with a mine.
const images = new Map();
for (const img of document.querySelectorAll('img[src$=".svg"]')) {
  const url = new URL(img.src);
  const icon = url.pathname.match(/\/assets\/([\w-]+)\.svg$/);
  if (icon && url.origin === location.origin) images.set(icon[1],url.href);
}
export const imageURL = name => images.get(name) ?? new URL("assets/"+name+".svg",clientRoot).href;
export function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}
export function picture(name) {
  const img = el("img");
  img.alt = "";
  img.src = imageURL(name);
  return img;
}

// Browsers with site storage disabled can still play with a working cookie.
export function setting(key, value, tab = false) {
  try {
    const store = tab ? sessionStorage : localStorage;
    key = "mms:" + key;
    if (value === undefined) return store.getItem(key);
    if (value === null) store.removeItem(key);
    else store.setItem(key, value);
  } catch { return null; }
}

// Saved versions belong to exactly one seat in one room.
export function saveRoom(id) {
  setting("resultSeq",null,true);
  setting("practiceVersion",null,true);
  setting("room",id,true);
}

let toastTimer;
export function toast(message) {
  const node = $("toast");
  node.textContent = message;
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => node.hidden = true, 3700);
}

export function show(id) {
  const dialog = $(id);
  if (id !== "restriction" && $("restriction").hasAttribute("data-locked")) return;
  if (!dialog.open) dialog.showModal();
  dialog.scrollTop = 0;
}

for (const button of document.querySelectorAll("[data-close]")) {
  button.onclick = () => button.closest("dialog").close();
}
for (const dialog of document.querySelectorAll("dialog")) {
  dialog.addEventListener("click", e => {
    if (e.target !== dialog || dialog.hasAttribute("data-locked")) return;
    const box = dialog.getBoundingClientRect();
    if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom) dialog.close("cancel");
  });
}

export function confirmAction(title, text, label) {
  const dialog = $("confirm");
  $("confirm-title").textContent = title;
  $("confirm-text").textContent = text;
  $("confirm-submit").textContent = label;
  dialog.returnValue = "cancel";
  show("confirm");
  return new Promise(resolve => dialog.addEventListener("close", () => resolve(dialog.returnValue === "ok"), {once: true}));
}

// Cookies are shared between tabs. Never put a credential in browser
// storage or send one over the channel. The server checks the opaque
// marker against the actual cookie on each account request and join.
export let sessionMarker;
let revision = 0, sessionChanges;
// Also retire requests when a remote password change revokes the session
// but this browser still has the original cookie.
export function discardAccountResponses() {
  revision++;
}
function invalidateSession() {
  sessionMarker = null;
  window.dispatchEvent(new Event("mms-session-changed"));
}
try {
  sessionChanges = new BroadcastChannel("mms-session");
  sessionChanges.onmessage = invalidateSession;
} catch { /* Request markers still work where channels are unavailable. */ }

let clockOffset = 0;
export function serverNow() {
  return Date.now() + clockOffset;
}

// A response can replace the cookie before its body delivers the new
// session marker. Keep background checks on the same side of that change.
const sessionWrites = new Set([
  "auth/guest","auth/login","auth/google","auth/signup","auth/setup",
  "auth/logout","auth/password","auth/reset","auth/delete"
]);
const changed = () => new Error(t("계정이 변경됐어요. 다시 시도해 주세요."));
let sessionWrite;
export async function api(path, data, options = {}) {
  if (path !== "presence") {
    const current = revision;
    while (sessionWrite) {
      await sessionWrite;
      // Never replay a request under a different account.
      if (current !== revision || options.signal?.aborted) throw changed();
    }
  }
  if (!sessionWrites.has(path)) return request(path,data,options);
  let finish;
  sessionWrite = new Promise(resolve=>{finish=resolve;});
  try {
    return await request(path,data,options);
  } finally {
    sessionWrite = null;
    finish();
  }
}

async function request(path, data, {keepalive = false, signal, onPresence, onHeaders}) {
  const options = {signal: AbortSignal.timeout(15000), keepalive};
  if (signal && AbortSignal.any) options.signal = AbortSignal.any([options.signal,signal]);
  const current = revision, session = path === "auth/session", tracked = path !== "presence";
  if (data !== undefined) Object.assign(options, {
    method: "POST", headers: {"Content-Type":"application/json"}, body: JSON.stringify(data)
  });
  if (onPresence) (options.headers ??= {})["X-MMS-Presence"] = "1";
  if (tracked && !session) {
    if (sessionMarker === null) throw changed();
    if (sessionMarker) (options.headers ??= {})["X-MMS-Session"] = sessionMarker;
  }
  let response;
  try { response = await fetch("/api/" + path, options); }
  catch { throw new Error(t("서버에 연결할 수 없어요. 네트워크를 확인해 주세요.")); }
  // The session response is never cached. Sample its Date header before
  // reading the body or waiting for another login to complete.
  const offset = session ? Date.parse(response.headers.get("Date")) - Date.now() : NaN;
  const result = await response.json().catch(() => ({}));
  // A request already in flight can report a revoked old session while
  // our own login is still completing. Check its revision afterwards.
  if (tracked && !sessionWrites.has(path)) {
    while (sessionWrite) await sessionWrite;
  }
  if (signal?.aborted) throw changed();
  if (tracked) {
    const next = response.headers.get("X-MMS-Session");
    if (current !== revision) throw changed();
    if (result.code === "session_changed" || result.code === "session" || (session && sessionMarker && next && next !== sessionMarker)) {
      invalidateSession();
      throw changed();
    }
    if (response.ok && next && next !== sessionMarker) {
      sessionMarker = next;
      if (!session) {
        discardAccountResponses();
        sessionChanges?.postMessage("changed");
      }
    }
  }
  if (!response.ok) {
    if (result.code === "suspended" && !session) window.dispatchEvent(new Event("mms-access-changed"));
    const error = new Error(t(result.error || "요청을 처리할 수 없어요. 다시 시도해 주세요."));
    error.code = result.code;
    error.status = response.status;
    throw error;
  }
  // HTTP dates only carry whole seconds.
  if (Number.isFinite(offset)) clockOffset = Math.abs(offset) > 1000 ? offset : 0;
  // Check existing session and presence responses, including after a phone
  // resumes a suspended tab. The update button lives only in the lobby.
  const version = response.headers.get("X-MMS-Client-Version");
  if (version) $("client-update").hidden = clientRoot.pathname === "/static/"+version+"/";
  onPresence?.(response.headers.get("X-MMS-Online"));
  onHeaders?.(response.headers);
  return result;
}

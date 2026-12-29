import {api, el} from "./ui.js";
import {t, language} from "./i18n.js";

// A receipt stays in the active form's closure. It cannot be used by a
// different browser session, another intent, or after the form is retired.
let pending;
export function stopGoogle(target) {
  if (target && target !== pending?.target) return;
  pending?.controller.abort();
  pending = null;
}

export async function googleButton(target, clientId, intent, onVerified) {
  stopGoogle();
  const controller = new AbortController();
  pending = {controller, target};
  const {signal} = controller;
  const status = el("small", t("Google 인증을 준비하고 있어요."));
  status.setAttribute("role", "status");
  target.hidden = false;
  target.replaceChildren(status);
  let busy = false;
  const timeout = setTimeout(() => failure(), 15000);
  signal.addEventListener("abort", () => {
    clearTimeout(timeout);
    target.replaceChildren();
    target.hidden = true;
  }, {once:true});

  function failure(message = t("Google 인증을 불러올 수 없어요.")) {
    if (signal.aborted) return;
    controller.abort();
    target.hidden = false;
    const retry = el("button", t("다시 시도"), "plain");
    retry.type = "button";
    retry.onclick = () => googleButton(target, clientId, intent, onVerified);
    const error = el("small", message, "error");
    error.setAttribute("role", "alert");
    target.replaceChildren(error, retry);
  }

  try {
    const {nonce} = await api("auth/google-nonce", {intent});
    if (signal.aborted) return;
    const frame = el("iframe");
    frame.className = "loading";
    frame.title = t(intent === "login" ? "Google로 로그인" : intent === "signup" ? "Google로 회원가입" : "Google로 본인 확인");
    frame.allow = "identity-credentials-get";
    frame.onload = () => frame.contentWindow?.postMessage({type:"setup", nonce, intent, clientId, language},location.origin);
    frame.src = "/google.html";
    window.addEventListener("message", async event => {
      if (event.origin !== location.origin || event.source !== frame.contentWindow || busy) return;
      const {type, credential} = event.data || {};
      if (type === "failed") return failure();
      if (type === "ready") {
        clearTimeout(timeout);
        frame.classList.remove("loading");
        status.hidden = true;
      }
      if (type !== "credential" || !credential) return;
      busy = true;
      clearTimeout(timeout);
      frame.hidden = true;
      status.hidden = false;
      status.textContent = t("Google 계정을 확인하고 있어요.");
      try {
        const check = await api("auth/google-verify", {intent, credential});
        if (signal.aborted) return;
        await onVerified(check);
        if (!signal.aborted) controller.abort();
      } catch (err) {
        if (intent === "login" && err.code === "google_unknown") {
          failure(t("연결된 계정이 없어요. 기존 아이디가 있다면 아이디로 로그인해 주세요."));
        } else if (intent === "signup" && err.code === "google_taken") {
          failure(t("이미 가입한 Google 계정이에요. 로그인으로 돌아가 주세요."));
        } else failure(err.message);
      }
    }, {signal});
    target.append(frame);
  } catch (err) { failure(err.message); }
}

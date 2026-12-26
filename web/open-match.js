import {liveAvatar} from "./avatar.js";
import {t} from "./i18n.js";
import {icon} from "./icons.js";
import {$, el} from "./ui.js";

function searchButton(button, status, retry, compact = false) {
  const busy = status === "searching";
  button.dataset.status = status;
  // Keep keyboard focus on the same button throughout a search.
  button.setAttribute("aria-disabled", String(busy));
  icon(button.querySelector("i"), status === "idle" ? "bolt" : "refresh");
  const progress = compact ? "찾는 중…" : "열린 방 찾는 중…";
  button.querySelector("span").textContent = t(busy ? progress : status === "idle" ? "열린 방 바로 입장" : retry);
}

function result(title, hint, failed = false) {
  const art = failed ? el("i") : liveAvatar({fur:"ginger", head:"bare", mood:"doze", neck:"scarf", accent:"blue"});
  if (failed) icon(art, "globe");
  art.setAttribute("aria-hidden","true");
  const copy = el("div");
  copy.append(el("strong",title), el("small",hint));
  return [art, copy];
}

// A search from the lobby has no seat. Let the player retry or start
// matchmaking with the draft settings already visible in the dialog.
export function lobbySearch(status = "idle", message = "") {
  const feedback = $("join-any-error");
  const retrying = status === "searching" && feedback.hasChildNodes();
  const hasResult = retrying || status === "empty" || status === "failed";
  const button = $("join-any");
  searchButton(button, status, "다시 찾기", retrying);
  $("open-match").dataset.status = status;
  $("join-any-info").hidden = hasResult;
  button.setAttribute("aria-describedby", hasResult ? feedback.id : "join-any-info");
  $("start").disabled = status === "searching";
  $("start").textContent = t(hasResult ? "이 조건으로 상대 찾기" : "상대 찾기");
  if (retrying) return;
  if (status === "empty") {
    feedback.replaceChildren(...result(t("지금은 열린 방이 없어요"),t("조건을 골라 대기해 보세요.")));
  } else if (status === "failed") {
    feedback.replaceChildren(...result(t("열린 방을 확인하지 못했어요"),message,true));
  } else {
    feedback.replaceChildren();
  }
  if (hasResult) $("open-match").scrollIntoView({block:"nearest"});
}

// A search from a waiting room keeps the original seat and ready state.
export function waitingSearch(status = "idle") {
  const feedback = $("switch-status");
  searchButton($("switch-any"), status, "열린 방 다시 찾기");
  $("ready").disabled = status === "searching";
  $("start-ai").inert = status === "searching";
  $("room-settings").disabled = status === "searching";
  if (status === "empty") {
    feedback.replaceChildren(...result(t("다른 열린 방이 없어요."),t("이 방에서 계속 상대를 찾고 있어요.")));
    feedback.scrollIntoView({block:"nearest"});
  } else if (status === "idle") {
    feedback.replaceChildren();
  }
}

window.addEventListener("mms-language", () => {
  if (!$("switch-any").hidden) waitingSearch($("switch-any").dataset.status);
});

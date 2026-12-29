import {t} from "./i18n.js";
import {$, api, el, show, toast} from "./ui.js";

const options = $("chat-options"), form = $("chat-report-form");
const reason = $("chat-reason"), submit = $("chat-report"), block = $("chat-block");
const list = $("chat-block-list"), players = $("blocked-players"), status = $("chat-block-status");
let roomId, selected, generation = 0;

export function setChatRoom(id) {
  roomId = id;
  options.close();
  list.close();
  selected = null;
  generation++;
  players.replaceChildren();
  $("chat-author").textContent = $("chat-original").textContent = "";
  form.reset();
}

export function pruneChatSelection(ids) {
  if (!selected || ids.has(selected.id)) return;
  $("chat-original").textContent = "";
  if (!form.inert) {
    options.close();
    selected = null;
  }
}
options.addEventListener("close", () => {
  if (options.open) return;
  selected = null;
  $("chat-author").textContent = $("chat-original").textContent = "";
  form.reset();
});

export function chatOptions(message) {
  const button = el("button", "•••", "chat-options plain");
  button.type = "button";
  button.title = t("채팅 신고 또는 차단");
  button.setAttribute("aria-label",t("{name} 님의 채팅 신고 또는 차단",message));
  button.setAttribute("aria-haspopup","dialog");
  button.onclick = () => {
    selected = message;
    form.reset();
    block.disabled = form.inert = false;
    submit.disabled = true;
    $("chat-action-error").textContent = "";
    $("chat-author").textContent = message.name;
    $("chat-original").textContent = message.text;
    show("chat-options");
  };
  return button;
}

reason.oninput = () => { submit.disabled = !reason.value.trim(); };
block.onclick = () => act(false);
form.onsubmit = event => {
  event.preventDefault();
  if (!submit.disabled) act(true);
};

async function act(report) {
  if (!roomId || !selected || block.disabled) return;
  const message = selected;
  const data = {roomId, messageId:message.id};
  if (report) Object.assign(data, {reason:reason.value.trim(), alsoBlock:$("chat-also-block").checked});
  block.disabled = form.inert = true;
  $("chat-action-error").textContent = "";
  try {
    await api(report ? "chat/report" : "chat/block",data);
    if (selected !== message) return;
    options.close();
    toast(t(!report ? "채팅을 차단했어요." : data.alsoBlock ? "신고를 접수하고 채팅을 차단했어요." : "신고를 접수했어요."));
  } catch (err) {
    if (selected === message) $("chat-action-error").textContent = err.message;
  } finally {
    if (selected === message) block.disabled = form.inert = false;
  }
}

$("chat-blocks").onclick = async () => {
  const request = ++generation;
  players.replaceChildren();
  status.textContent = t("불러오는 중…");
  show("chat-block-list");
  try {
    const {blocks} = await api("chat/blocks");
    if (request !== generation) return;
    status.textContent = blocks.length ? "" : t("차단한 플레이어가 없어요.");
    for (const entry of blocks) {
      const row = el("div");
      const author = el("span");
      author.append(el("bdi",entry.name));
      if (entry.guest) author.append(el("small",t("게스트")));
      const remove = el("button",t("차단 해제"),"secondary");
      remove.setAttribute("aria-label",t("{name} 님 차단 해제",entry));
      remove.onclick = async () => {
        remove.disabled = true;
        try {
          await api("chat/unblock",{roomId,blockId:entry.id});
          if (request !== generation) return;
          const next = row.nextElementSibling || row.previousElementSibling;
          row.remove();
          status.textContent = t("차단을 해제했어요.");
          (next?.querySelector("button") || list.querySelector("[data-close]")).focus();
        } catch (err) {
          if (request === generation) status.textContent = err.message;
          remove.disabled = false;
        }
      };
      row.append(author,remove);
      players.append(row);
    }
  } catch (err) {
    if (request === generation) status.textContent = err.message;
  }
};

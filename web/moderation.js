import {language, t} from "./i18n.js";
import {icon} from "./icons.js";
import {$, api, confirmAction, el, show} from "./ui.js";

const reports = $("reports"), list = $("report-list"), status = $("reports-status");
const review = $("report-review"), form = $("review-form"), chat = $("review-chat");
const reason = $("review-action-reason"), remove = $("review-delete"), permanent = $("suspend-permanent");
const permanentUntil = 253402300799999;
const actions = ["mute","suspend"];
let entries = [], reviewed = false, selected, revision = 0, expiryTimer;

function date(ms) {
  return new Date(ms).toLocaleString(language,{dateStyle:"medium",timeStyle:"short"});
}

function player(name, guest) {
  return guest ? t("게스트 · {name}",{name}) : name;
}

function renderList() {
  expireEvidence();
  const pending = entries.filter(entry => !entry.reviewedAt).length;
  $("reports-pending").querySelector("span").textContent = pending;
  $("reports-reviewed").querySelector("span").textContent = entries.length - pending;
  $("reports-pending").setAttribute("aria-pressed",String(!reviewed));
  $("reports-reviewed").setAttribute("aria-pressed",String(reviewed));
  list.replaceChildren();
  for (const entry of entries) {
    if (!!entry.reviewedAt !== reviewed) continue;
    const button = el("button"), text = el("span"), arrow = el("i");
    button.setAttribute("aria-haspopup","dialog");
    icon(arrow,"right");
    text.append(el("strong",player(entry.targetName,entry.targetGuest)));
    if (entry.reason) text.append(el("bdi",entry.reason));
    text.append(el("small",date(entry.createdAt) + " · " + entry.roomId));
    button.append(text,arrow);
    button.onclick = () => openReview(entry);
    list.append(button);
  }
  status.textContent = list.childElementCount ? "" : t(reviewed ? "처리한 신고가 없어요." : "검토할 신고가 없어요.");
  list.scrollTop = 0;
}

async function refresh() {
  const request = ++revision;
  const toolbar = reports.querySelectorAll(".report-toolbar button");
  for (const button of toolbar) button.disabled = true;
  entries = [];
  renderList();
  status.textContent = t("신고를 불러오고 있어요.");
  try {
    const response = await api("reports");
    if (request !== revision || !reports.open) return;
    entries = response.reports || [];
    renderList();
  } catch (err) {
    if (request === revision) status.textContent = err.message;
  } finally {
    if (request === revision) {
      for (const button of toolbar) button.disabled = false;
    }
  }
}

function clearReview() {
  selected = null;
  form.reset();
  for (const id of ["review-target","review-reporter","review-reason","review-chat",
    "review-meta","review-outcome","review-error"]) $(id).replaceChildren();
}

function clearReports() {
  revision++;
  clearTimeout(expiryTimer);
  entries = [];
  for (const count of reports.querySelectorAll(".report-tabs span")) count.textContent = "";
  list.replaceChildren();
  status.textContent = "";
  clearReview();
}

export function setupModeration(admin) {
  $("open-reports").hidden = !admin;
  if (!admin) {
    review.close();
    reports.close();
    clearReports();
  }
}

$("open-reports").onclick = () => {
  reviewed = false;
  show("reports");
  refresh();
};
reports.onclose = clearReports;
review.onclose = clearReview;
$("reports-refresh").onclick = refresh;
$("reports-pending").onclick = () => { reviewed = false; renderList(); };
$("reports-reviewed").onclick = () => { reviewed = true; renderList(); };

function identity(name, guest, id) {
  const info = el("details");
  info.append(el("summary",player(name,guest)),el("span",id));
  return info;
}

function renderDecision(entry) {
  const outcome = $("review-outcome");
  $("review-reason-title").hidden = $("review-reason").hidden = !entry.reason;
  $("review-reason").textContent = entry.reason || "";
  form.hidden = !!entry.reviewedAt;
  outcome.hidden = !entry.reviewedAt;
  if (!entry.reviewedAt) return;
  outcome.replaceChildren(el("strong",t("처리 완료") + " · " + date(entry.reviewedAt)));
  if (entry.muteUntil) outcome.append(el("div",t("채팅 금지 종료 · {date}",{date:date(entry.muteUntil)})));
  if (entry.suspendUntil === permanentUntil) outcome.append(el("div",t("영구 정지")));
  else if (entry.suspendUntil) outcome.append(el("div",t("계정 정지 종료 · {date}",{date:date(entry.suspendUntil)})));
  if (!entry.muteUntil && !entry.suspendUntil) outcome.append(el("div",t("조치 없이 종결했어요.")));
  if (entry.actionReason) outcome.append(el("div",t("조치 사유 · {reason}",{reason:entry.actionReason})));
}

// A tab can outlive a report's evidence. Drop it from both the open
// review and the cached list even when the admin keeps the dialog open.
function expireEvidence() {
  clearTimeout(expiryTimer);
  const now = Date.now();
  let next = Infinity;
  for (const entry of entries) {
    let until = entry.expiresAt || (entry.createdAt || 0) + 30*86400000;
    if (entry.reviewedAt) {
      entry.reason = "";
      until = Math.min(until,Math.max(entry.muteUntil || 0,entry.suspendUntil || 0));
      entry.messages = entry.messages?.filter(msg => msg.id === entry.messageId);
    }
    if (until <= now) {
      entry.messages = [];
      entry.reason = entry.actionReason = "";
    } else {
      next = Math.min(next,until);
    }
  }
  if (selected) {
    renderChat(selected);
    renderDecision(selected);
  }
  if (next !== Infinity) expiryTimer = setTimeout(renderList,Math.min(2147483647,next-now));
}
document.addEventListener("visibilitychange",() => {
  if (!document.hidden && reports.open) expireEvidence();
});

function renderChat(entry) {
  chat.replaceChildren();
  for (const msg of entry.messages || []) {
    const row = el("li");
    if (msg.id === entry.messageId) {
      row.className = "reported";
      row.append(el("strong",t("신고된 메시지")));
    }
    row.append(el("b",msg.playerId.toUpperCase() + " · " + msg.name));
    if (msg.sentAt) row.append(el("time",new Date(msg.sentAt).toLocaleTimeString(language)));
    row.append(el("bdi",msg.text));
    chat.append(row);
  }
  chat.hidden = !chat.childElementCount;
  $("review-chat-empty").hidden = !chat.hidden;
}

function openReview(entry) {
  selected = entry;
  $("review-meta").textContent = t("방 {code}",{code:entry.roomId}) + " · " + date(entry.createdAt);
  $("review-target").replaceChildren(identity(entry.targetName,entry.targetGuest,entry.targetId));
  $("review-reporter").replaceChildren(identity(entry.reporterName,entry.reporterGuest,entry.reporterId));
  $("review-guest").hidden = !entry.targetGuest;
  expireEvidence();
  form.reset();
  form.inert = remove.disabled = !!entry.busy;
  updateControls();
  show("report-review");
  const mark = chat.querySelector(".reported");
  if (mark) chat.scrollTop = mark.offsetTop - (chat.clientHeight - mark.offsetHeight)/2;
}

function updateControls() {
  const enabled = actions.some(action => $(action+"-enabled").checked);
  const suspend = $("suspend-enabled").checked;
  $("review-suspension").hidden = !suspend;
  $("permanent-option").hidden = !!selected.targetGuest;
  permanent.disabled = !suspend || !!selected.targetGuest;
  if (permanent.disabled) permanent.checked = false;
  $("suspend-hint").textContent = t(permanent.checked ?
    "영구 정지하면 모든 기능을 이용할 수 없어요. 이 조치는 되돌릴 수 없어요." : "정지 기간에도 로비 기능은 이용할 수 있어요.");
  for (const action of actions) {
    const duration = $(action+"-duration"), unit = $(action+"-unit");
    duration.disabled = unit.disabled = !$(action+"-enabled").checked || action === "suspend" && permanent.checked;
    duration.max = 525600 / Number(unit.value);
  }
  $("review-reason-field").hidden = reason.disabled = !enabled;
  $("review-error").textContent = "";
  $("review-submit").className = enabled ? "primary" : "secondary";
  $("review-submit").textContent = t(permanent.checked ? "영구 정지 적용" : enabled ? "조치 적용" : "조치 없이 종결");
}

async function changeReport(entry, action, data) {
  if (entry !== selected || entry.busy) return;
  $("review-error").textContent = "";
  entry.busy = form.inert = remove.disabled = true;
  try {
    const {report} = await api("reports/"+action,data);
    if (!entries.includes(entry)) return;
    if (action === "delete") {
      entries = entries.filter(item => item !== entry);
      if (selected === entry) {
        review.close();
        clearReview();
        $(reviewed ? "reports-reviewed" : "reports-pending").focus();
      }
    } else {
      // Replace the entire transcript, including when the response omits it.
      Object.assign(entry,report,{messages:report.messages || []});
      if (selected === entry) reason.value = "";
    }
    renderList();
    if (selected === entry) $("review-back").focus();
  } catch (err) {
    if (selected === entry) $("review-error").textContent = err.message;
  } finally {
    entry.busy = false;
    if (selected === entry) form.inert = remove.disabled = false;
  }
}

remove.onclick = async () => {
  const entry = selected;
  if (!entry || entry.busy) return;
  const text = player(entry.targetName,entry.targetGuest) + "\n" +
    t("삭제한 신고는 복구할 수 없어요. 적용 중인 채팅 금지와 계정 정지는 유지돼요.");
  if (await confirmAction(t("신고 기록을 삭제할까요?"),text,t("삭제"))) {
    await changeReport(entry,"delete",{id:entry.id});
  }
};

form.oninput = updateControls;
form.onsubmit = async event => {
  event.preventDefault();
  const entry = selected;
  if (!entry || entry.reviewedAt || form.inert) return;
  const decision = {id:entry.id, muteMinutes:0, suspendMinutes:0, permanent:permanent.checked,
    actionReason:reason.disabled ? "" : reason.value.trim()};
  const details = [player(entry.targetName,entry.targetGuest)];
  for (const action of actions) {
    if (!$(action+"-enabled").checked) continue;
    if (action === "suspend" && decision.permanent) {
      details.push(t("영구 정지하면 모든 기능을 이용할 수 없어요. 이 조치는 되돌릴 수 없어요."));
      continue;
    }
    const value = $(action+"-duration").valueAsNumber, unit = $(action+"-unit").value;
    decision[action+"Minutes"] = value * Number(unit);
    const duration = value.toLocaleString(language,{
      style:"unit", unit:{1:"minute",60:"hour",1440:"day"}[unit], unitDisplay:"long"
    });
    details.push(t(action === "mute" ? "채팅 금지" : "계정 정지") + " · " + duration);
  }
  if (decision.actionReason) details.push(t("조치 사유 · {reason}",{reason:decision.actionReason}));
  const title = t(decision.permanent ? "이 계정을 영구 정지할까요?" :
    details.length === 1 ? "조치 없이 종결할까요?" : "이 조치를 적용할까요?");
  const confirmed = await confirmAction(title,details.join("\n"),$("review-submit").textContent);
  if (confirmed) await changeReport(entry,"review",decision);
};

import {language, t} from "./i18n.js";
import {icon} from "./icons.js";
import {$, api, confirmAction, el, show} from "./ui.js";

const reports = $("reports"), list = $("report-list"), status = $("reports-status");
const review = $("report-review"), form = $("review-form"), chat = $("review-chat");
const reason = $("review-action-reason"), remove = $("review-delete"), permanent = $("suspend-permanent");
const permanentUntil = 253402300799999;
const actions = ["mute","suspend"];
const tabs = ["pending","reviewed","active"];
let entries = [], tab = "pending", selected, revision = 0, expiryTimer;

function date(ms) {
  return new Date(ms).toLocaleString(language,{dateStyle:"medium",timeStyle:"short"});
}

function player(name, guest) {
  return guest ? t("게스트 · {name}",{name}) : name;
}

function renderList() {
  for (const name of tabs) $("reports-"+name).setAttribute("aria-pressed",String(tab === name));
  list.replaceChildren();
  if (tab === "active") {
    for (const count of reports.querySelectorAll(".report-tabs span")) count.textContent = "";
    renderRestrictions();
    return;
  }
  const reviewed = tab === "reviewed";
  expireEvidence();
  const pending = entries.filter(entry => !entry.reviewedAt).length;
  $("reports-pending").querySelector("span").textContent = pending;
  $("reports-reviewed").querySelector("span").textContent = entries.length - pending;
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

function lockToolbar(locked) {
  for (const button of reports.querySelectorAll(".report-toolbar button")) button.disabled = locked;
}

async function refresh(notice = "") {
  const request = ++revision;
  lockToolbar(true);
  clearTimeout(expiryTimer);
  clearReview();
  list.inert = false;
  entries = [];
  renderList();
  const key = tab === "active" ? "restrictions" : "reports";
  status.textContent = t(tab === "active" ? "제재 목록을 불러오고 있어요." : "신고를 불러오고 있어요.");
  try {
    const response = await api(key);
    if (request !== revision || !reports.open) return;
    entries = response[key] || [];
    renderList();
    if (notice) status.textContent = (notice + " " + status.textContent).trim();
  } catch (err) {
    if (request === revision) status.textContent = err.message;
  } finally {
    if (request === revision) lockToolbar(false);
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
  tab = "pending";
  show("reports");
  refresh();
};
reports.onclose = clearReports;
review.onclose = clearReview;
$("reports-refresh").onclick = () => refresh();
for (const name of tabs) $("reports-"+name).onclick = () => {
  if (tab === name) return;
  // Reports and active restrictions are separate datasets. Discard the old
  // one on every switch so a lift cannot leave stale evidence in the browser.
  const reload = tab === "active" || name === "active";
  tab = name;
  if (reload) refresh();
  else renderList();
};
$("review-active").onclick = async () => {
  const id = selected.targetId;
  review.close();
  tab = "active";
  await refresh();
  if (reports.open && tab === "active") {
    const row = list.querySelector('[data-target-id="'+CSS.escape(id)+'"]');
    (row || $("reports-active")).focus();
  }
};

function deadline(action, until) {
  if (action === "suspend" && until === permanentUntil) return t("영구 정지");
  return t(action === "mute" ? "채팅 금지 종료 · {date}" : "계정 정지 종료 · {date}",{date:date(until)});
}

function renderRestrictions() {
  const now = Date.now();
  let next = Infinity;
  for (const entry of entries) {
    const active = actions.filter(action => entry[action+"Until"] > now);
    if (!active.length) continue;
    const row = el("article",undefined,"restriction-row"), buttons = el("div",undefined,"lift-actions");
    row.dataset.targetId = entry.targetId;
    row.tabIndex = -1;
    const name = player(entry.targetName || entry.targetId,entry.targetGuest);
    row.append(el("strong",name));
    if (entry.targetName) row.append(el("small",entry.targetId));
    for (const action of active) {
      const until = entry[action+"Until"];
      const line = el("p",deadline(action,until));
      if (until === permanentUntil) line.className = "permanent";
      row.append(line);
      next = Math.min(next,until);
    }
    const add = (action,label) => {
      const button = el("button",t(label));
      button.dataset.lift = action;
      button.setAttribute("aria-haspopup","dialog");
      button.setAttribute("aria-label",t(label) + " · " + name);
      button.onclick = () => lift(entry,active,action,button.textContent);
      buttons.append(button);
    };
    if (active.includes("mute")) add("mute","채팅 금지 해제");
    if (active.includes("suspend")) add("suspend","계정 정지 해제");
    if (active.length === 2) add("both","모두 해제");
    row.append(buttons);
    list.append(row);
  }
  status.textContent = list.childElementCount ? "" : t("현재 제재 중인 플레이어가 없어요.");
  if (next !== Infinity) expiryTimer = setTimeout(refresh,Math.min(2147483647,next-now));
}

async function lift(entry,active,action,label) {
  const title = {mute:"채팅 금지를 해제할까요?",suspend:"계정 정지를 해제할까요?",both:"채팅 금지와 계정 정지를 모두 해제할까요?"};
  const details = [player(entry.targetName || entry.targetId,entry.targetGuest)];
  if (entry.targetName) details.push(entry.targetId);
  for (const kind of active) {
    if (action === "both" || action === kind) details.push(deadline(kind,entry[kind+"Until"]));
  }
  if (active.length === 2 && action !== "both") details.push(t("다른 제재는 그대로 유지돼요."));
  if (!await confirmAction(t(title[action]),details.join("\n"),label)) return;
  // A timed restriction may have expired while the confirmation was open.
  if (!entries.includes(entry)) {
    if (reports.open && tab === "active") status.textContent = t("제재 상태가 변경됐어요. 목록을 새로고침하고 다시 확인해 주세요.");
    return;
  }
  const request = ++revision;
  clearTimeout(expiryTimer);
  lockToolbar(true);
  list.inert = true;
  try {
    await api("restrictions/lift",{targetId:entry.targetId,version:entry.version,
      mute:action !== "suspend",suspend:action !== "mute"});
    if (request !== revision) return;
    list.inert = false;
    await refresh(t(action === "both" ? "두 제재를 모두 해제했어요." : "제재를 해제했어요."));
    if (reports.open && tab === "active") $("reports-active").focus();
  } catch (err) {
    if (request !== revision) return;
    list.inert = false;
    lockToolbar(false);
    if (err.status === 404 || err.status === 409) {
      entries = [];
      list.replaceChildren();
    }
    status.textContent = err.message;
    $("reports-refresh").focus();
  }
}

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
  $("review-active").hidden = !entry.reviewedAt || Math.max(entry.muteUntil || 0,entry.suspendUntil || 0) <= Date.now();
  if (!entry.reviewedAt) return;
  outcome.replaceChildren(el("strong",t("처리 완료") + " · " + date(entry.reviewedAt)));
  for (const action of actions) {
    const lifted = entry[action+"LiftedAt"], until = entry[action+"Until"];
    if (lifted) outcome.append(el("div",t(action === "mute" ? "채팅 금지 해제 · {date}" : "계정 정지 해제 · {date}",{date:date(lifted)})));
    else if (until) outcome.append(el("div",deadline(action,until)));
  }
  if (!entry.muteUntil && !entry.suspendUntil && !entry.muteLiftedAt && !entry.suspendLiftedAt) {
    outcome.append(el("div",t("조치 없이 종결했어요.")));
  }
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
  if (!document.hidden && reports.open && tab !== "active") expireEvidence();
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
    "영구 정지하면 관리자가 해제할 때까지 모든 기능을 이용할 수 없어요." : "정지 기간에도 로비 기능은 이용할 수 있어요.");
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
        $("reports-"+tab).focus();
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
      details.push(t("영구 정지하면 관리자가 해제할 때까지 모든 기능을 이용할 수 없어요."));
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

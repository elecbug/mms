import {language, t} from "./i18n.js";
import {icon} from "./icons.js";
import {$, api, confirmAction, el, show} from "./ui.js";

const reports = $("reports"), list = $("report-list"), status = $("reports-status");
const review = $("report-review"), form = $("review-form"), chat = $("review-chat");
const actions = ["mute","suspend"];
let entries = [], reviewed = false, selected, revision = 0;

function date(ms) {
  return new Date(ms).toLocaleString(language,{dateStyle:"medium",timeStyle:"short"});
}

function player(name, guest) {
  return guest ? t("게스트 · {name}",{name}) : name;
}

function renderList() {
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
    text.append(el("strong",player(entry.targetName,entry.targetGuest)),
      el("bdi",entry.reason),el("small",date(entry.createdAt) + " · " + entry.roomId));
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
  for (const id of ["review-target","review-reporter","review-reason","review-chat",
    "review-meta","review-outcome","review-error"]) $(id).replaceChildren();
}

function clearReports() {
  revision++;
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
  form.hidden = !!entry.reviewedAt;
  outcome.hidden = !entry.reviewedAt;
  if (!entry.reviewedAt) return;
  outcome.replaceChildren(el("strong",t("처리 완료") + " · " + date(entry.reviewedAt)));
  if (entry.muteUntil) outcome.append(el("div",t("채팅 금지 종료 · {date}",{date:date(entry.muteUntil)})));
  if (entry.suspendUntil) outcome.append(el("div",t("계정 정지 종료 · {date}",{date:date(entry.suspendUntil)})));
  if (!entry.muteUntil && !entry.suspendUntil) outcome.append(el("div",t("조치 없이 종결했어요.")));
}

function openReview(entry) {
  selected = entry;
  $("review-meta").textContent = t("방 {code}",{code:entry.roomId}) + " · " + date(entry.createdAt);
  $("review-target").replaceChildren(identity(entry.targetName,entry.targetGuest,entry.targetId));
  $("review-reporter").replaceChildren(identity(entry.reporterName,entry.reporterGuest,entry.reporterId));
  $("review-reason").textContent = entry.reason;
  $("review-guest").hidden = !entry.targetGuest;
  chat.replaceChildren();
  for (const msg of entry.messages) {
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
  form.reset();
  form.inert = false;
  updateControls();
  renderDecision(entry);
  show("report-review");
  const mark = chat.querySelector(".reported");
  if (mark) chat.scrollTop = mark.offsetTop - (chat.clientHeight - mark.offsetHeight)/2;
}

function updateControls() {
  const enabled = actions.some(action => $(action+"-enabled").checked);
  for (const action of actions) {
    const duration = $(action+"-duration"), unit = $(action+"-unit");
    duration.disabled = unit.disabled = !$(action+"-enabled").checked;
    duration.max = 525600 / Number(unit.value);
  }
  $("review-error").textContent = "";
  $("review-submit").className = enabled ? "primary" : "secondary";
  $("review-submit").textContent = t(enabled ? "조치 적용" : "조치 없이 종결");
}

form.oninput = updateControls;
form.onsubmit = async event => {
  event.preventDefault();
  const entry = selected;
  if (!entry || entry.reviewedAt || form.inert) return;
  const decision = {id:entry.id, muteMinutes:0, suspendMinutes:0};
  const details = [player(entry.targetName,entry.targetGuest)];
  for (const action of actions) {
    if (!$(action+"-enabled").checked) continue;
    const value = $(action+"-duration").valueAsNumber, unit = $(action+"-unit").value;
    decision[action+"Minutes"] = value * Number(unit);
    const duration = value.toLocaleString(language,{
      style:"unit", unit:{1:"minute",60:"hour",1440:"day"}[unit], unitDisplay:"long"
    });
    details.push(t(action === "mute" ? "채팅 금지" : "계정 정지") + " · " + duration);
  }
  const title = t(details.length === 1 ? "조치 없이 종결할까요?" : "이 조치를 적용할까요?");
  const confirmed = await confirmAction(title,details.join("\n"),$("review-submit").textContent);
  if (!confirmed || selected !== entry) return;
  form.inert = true;
  try {
    const {report} = await api("reports/review",decision);
    if (!entries.includes(entry)) return;
    Object.assign(entry,report);
    renderList();
    if (selected === entry) {
      renderDecision(entry);
      $("review-back").focus();
    }
  } catch (err) {
    if (selected === entry) $("review-error").textContent = err.message;
  } finally {
    if (selected === entry) form.inert = false;
  }
};

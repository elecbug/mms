import {customize, displayAvatar, guestAvatar} from "./avatar.js";
import {$, api, confirmAction, el, setting, show, toast} from "./ui.js";
import {browserLanguage, language, localLanguage, preference, saveLocalLanguage, t, useLanguage} from "./i18n.js";
import {googleButton, stopGoogle} from "./google.js";

export let config;
let guestLanguage = localLanguage();
const inLobby = () => $("room").hidden;
const isMember = () => !!config?.user && !config.user.guest;
const googleAvailable = () => !!config?.googleClientId;

function updateLabels() {
  if (!config) return;
  const user = config.user;
  $("account-label").textContent = isMember() ? user.name : t("로그인");
  $("nickname").hidden = isMember();
  $("nickname-text").textContent = user?.guest ? t("게스트 · {name}", user) : t("게스트 닉네임 설정");
  $("normal-rule").textContent = t("지뢰 −{minePenalty}점 · 계속 진행", config);
  $("normal-guide").textContent = t("일반에서는 지뢰를 밟으면 {minePenalty}점이 깎이고 나만 그 칸이 막혀요. 확인한 지뢰는 내 화면에만 보이며 깃발처럼 계산해요. 점수는 음수가 될 수 있어요.", config);
  $("score-rule").textContent = t("아무도 안전한 칸을 열지 않는 동안 초당 {scoreRate}점씩 쌓여요. 다음에 안전한 칸을 열면 보너스와 칸당 {cellBonus}점을 받아요. 연속으로 열면 보너스에 최대 1.5배가 적용돼요.", config);
  $("idle-rule").textContent = t("하드코어에서는 {idleSeconds}초 동안 아무도 안전한 칸을 열지 않으면 한 칸이 자동으로 열리고 보너스와 콤보가 초기화돼요. 두 모드 모두 연결이 끊긴 후 {graceSeconds}초 안에 돌아오지 않으면 탈락할 수 있어요.", config);
}
window.addEventListener("mms-language", updateLabels);

function updateUser(user) {
  config.user = user;
  displayAvatar(user?.avatar || guestAvatar());
  useLanguage(isMember() ? user.language : guestLanguage);
  updateLabels();
}
export async function loadSession() {
  config = await api("auth/session");
  updateUser(config.user);
}
export async function ensurePlayer() {
  if (!config) await loadSession();
  if (!config.user) updateUser(await api("auth/guest", {language, avatar:guestAvatar()}));
}

const choices = [...document.querySelectorAll("[data-language]")];
$("language").onclick = async () => {
  try {
    if (!config) await loadSession();
    $("language-info").textContent = t(isMember() ? "이 계정으로 로그인한 모든 기기에 적용돼요." : "이 브라우저에 저장돼요. 로그인하면 계정 설정을 사용해요.");
    $("language-error").textContent = "";
    $("browser-language").textContent = browserLanguage() === "ko" ? "한국어" : "English";
    for (const button of choices) button.setAttribute("aria-pressed", String(button.dataset.language === preference));
    show("languages");
    choices.find(button => button.dataset.language === preference)?.focus();
  } catch (err) { toast(err.message); }
};
for (const choice of choices) choice.onclick = async () => {
  const value = choice.dataset.language;
  for (const button of choices) button.disabled = true;
  try {
    if (isMember()) {
      await api("auth/language", {language:value});
      config.user.language = value;
    } else {
      guestLanguage = value;
      saveLocalLanguage(value);
    }
    $("languages").close();
    useLanguage(value);
    toast(t("언어 설정을 저장했어요."));
  } catch (err) {
    $("language-error").textContent = err.message;
  } finally { for (const button of choices) button.disabled = false; }
};

const authLabels = {
  login: ["로그인", "계정에 대전 결과와 전적을 저장하세요.", "로그인"],
  signup: ["회원가입", "먼저 Gmail 또는 Google Workspace 계정을 인증한 뒤 닉네임과 비밀번호를 정해 주세요.", "가입 완료"],
  guest: ["게스트 닉네임", "게스트는 전적이 저장되지 않아요.", "닉네임 저장"]
};

function fields(row, enabled) {
  $(row).hidden = !enabled;
  for (const input of $(row).querySelectorAll("input")) input.disabled = !enabled;
}

function verified(id, check, retry) {
  const line = $(id);
  line.hidden = false;
  const label = check.name ? check.name + " · " + check.email : check.email;
  const button = el("button", t("변경"), "plain");
  button.type = "button";
  button.onclick = retry;
  line.replaceChildren(el("span", t("인증 완료 · {account}", {account:label})), button);
}

function clearAuth() {
  stopGoogle($("google"));
  $("google").replaceChildren();
  $("google").hidden = $("auth-verified").hidden = true;
  $("auth-verified").replaceChildren();
  $("auth-form").reset();
  $("auth-form").onsubmit = null;
}
$("auth").onclose = () => { if (!$("auth").open) clearAuth(); };

function openAuth(mode, initial = "") {
  if (!inLobby()) return toast(t("계정은 로비에서 변경할 수 있어요."));
  clearAuth();
  const [title, sub, label] = authLabels[mode];
  const signup = mode === "signup", login = mode === "login";
  const form = $("auth-form"), error = $("auth-error");
  const invite = signup && config.signupMode === "invite";
  let proof;
  $("auth-title").textContent = t(title);
  $("auth-sub").textContent = t(sub);
  $("auth-submit").textContent = t(label);
  $("auth-submit").disabled = false;
  error.textContent = "";
  form.hidden = signup;
  $("name").value = initial;
  fields("password-row", login || signup);
  fields("repeat-row", signup);
  fields("invite-row", invite);
  $("invite-input").required = invite;
  $("password").autocomplete = signup ? "new-password" : "current-password";
  $("password").minLength = signup ? 10 : 1;
  $("password").placeholder = t(signup ? "10~128자" : "비밀번호 입력");
  $("switch-auth").hidden = mode === "guest" || (login && (config.signupMode === "closed" || !googleAvailable()));
  $("switch-auth").textContent = t(login ? "새 계정 만들기" : "로그인으로 돌아가기");
  $("switch-auth").onclick = () => openAuth(login ? "signup" : "login");
  $("or-password").hidden = $("forgot-password").hidden = !login || !googleAvailable();
  $("auth-unavailable").hidden = !login || googleAvailable();
  show("auth");

  async function submit(action, data) {
    if ($("auth-submit").disabled) return;
    $("auth-submit").disabled = $("switch-auth").disabled = $("forgot-password").disabled = true;
    error.textContent = "";
    try {
      const user = await api("auth/" + action, data);
      updateUser(user);
      setting("room", null, true);
      $("auth").close();
      toast(t(user.guest ? "닉네임을 저장했어요." : "{name} 님, 반가워요!", user));
    } catch (err) {
      if (action === "google") throw err;
      if (signup && err.code === "google_expired") openAuth("signup", $("name").value);
      error.textContent = err.message;
    } finally {
      $("auth-submit").disabled = $("switch-auth").disabled = $("forgot-password").disabled = false;
    }
  }
  if (mode !== "guest" && googleAvailable()) {
    googleButton($("google"), config.googleClientId, mode, async check => {
      if (login) return submit("google", {proof:check.proof});
      proof = check.proof;
      verified("auth-verified", check, () => openAuth("signup", $("name").value));
      form.hidden = false;
      $("name").focus();
    });
  }
  if (!signup) $("name").focus();
  form.onsubmit = e => {
    e.preventDefault();
    if (signup && !proof) return;
    if (signup && $("password").value !== $("repeat-password").value) {
      error.textContent = t("비밀번호가 일치하지 않아요.");
      return $("repeat-password").focus();
    }
    const data = Object.fromEntries(new FormData(form));
    if (signup) Object.assign(data, {proof, language:preference, avatar:config.user?.avatar || guestAvatar()});
    if (mode === "guest") Object.assign(data, {language, avatar:config.user?.avatar || guestAvatar()});
    submit(mode, data);
  };
}

function renderStats(stats) {
  const total = stats.wins + stats.losses + stats.draws;
  const groups = [[stats.wins, "승"], [stats.losses, "패"], [stats.draws, "무"], [total ? Math.round(stats.wins * 100 / total) + "%" : "–", "승률"]];
  $("summary").replaceChildren(...groups.map(([value, label]) => {
    const item = el("div", t(label));
    item.prepend(el("b", value));
    return item;
  }));
  const history = $("history");
  history.replaceChildren();
  history.hidden = !stats.recent?.length;
  $("empty-history").hidden = !history.hidden;
  history.scrollTop = 0;
  for (const item of stats.recent || []) {
    const row = el("li");
    const outcome = {win:"승리", loss:"패배", draw:"무승부"}[item.outcome];
    const date = new Date(item.at).toLocaleDateString(language, {month:"numeric", day:"numeric"});
    const detail = {resign:"기권",score:"점수",disconnect:"연결 종료",mine:"지뢰",draw:"동점",survival:"최후 생존"}[item.reason];
    const info = el("span", t(item.gameMode === "normal" ? "일반" : "하드코어") + " · " + t((item.capacity || 2) + "인"));
    info.append(el("small", "vs " + item.opponent));
    const score = item.capacity > 2 ? t("{score}점", {score:item.score.toFixed(1)}) : item.score.toFixed(1) + " : " + item.otherScore.toFixed(1);
    row.append(el("b", t(outcome), item.outcome), info, el("small", [score,t(detail),date].join(" · ")));
    history.append(row);
  }
}

async function profile() {
  try {
    if (!config) await loadSession();
    if (!isMember()) return openAuth("login");
    const stats = await api("profile");
    const user = config.user;
    $("profile-name").textContent = t("{name} · 최고 점수 {score}", {name:user.name, score:stats.bestScore.toFixed(1)});
    $("profile-actions").hidden = !inLobby();
    $("link-status").textContent = t(user.google ? "Google 연결됨" : "Google 미연결");
    $("link-google").textContent = t(user.google ? "계정 교체" : "Google 연결");
    $("link-google").hidden = !googleAvailable() || !user.hasPassword;
    $("change-password").hidden = !user.hasPassword;
    $("reset-password").hidden = !googleAvailable() || !user.google;
    $("reset-password").textContent = t(user.hasPassword ? "비밀번호 재설정" : "비밀번호 설정");
    $("delete-account").hidden = !user.hasPassword && !googleAvailable();
    renderStats(stats);
    show("profile");
  } catch (err) {
    if (err.status === 401) {
      updateUser(null);
      openAuth("login");
    } else toast(err.message);
  }
}

$("nickname").onclick = async () => {
  try {
    if (!config) await loadSession();
    openAuth("guest", config.user?.name || "");
  } catch (err) { toast(err.message); }
};
$("record").onclick = $("account").onclick = profile;

function clearManage() {
  stopGoogle($("verify-google"));
  $("verify-google").replaceChildren();
  $("verify-google").hidden = $("manage-verified").hidden = true;
  $("manage-verified").replaceChildren();
  $("manage-form").reset();
  $("manage-form").onsubmit = null;
}
$("manage").onclose = () => { if (!$("manage").open) clearManage(); };

function manage(operation, googleDelete = false) {
  const user = config.user;
  const member = isMember();
  $("profile").close();
  $("auth").close();
  clearManage();
  const deleting = operation === "delete", linking = operation === "link", resetting = operation === "reset";
  const google = resetting || linking || googleDelete;
  const button = $("manage-submit"), form = $("manage-form"), error = $("manage-error");
  const title = deleting ? "회원 탈퇴" : linking ? (user.google ? "Google 계정 교체" : "Google 계정 연결") :
    resetting ? (member && !user.hasPassword ? "비밀번호 설정" : "비밀번호 재설정") : "비밀번호 변경";
  let proof;
  button.textContent = $("manage-title").textContent = t(title);
  button.classList.toggle("danger", deleting);
  error.textContent = "";
  $("manage-text").textContent = t(deleting
    ? "계정과 내 전적이 영구 삭제돼요. 상대의 전적에 남은 닉네임과 진행 중인 방 정보는 유지될 수 있어요."
    : linking ? "연결할 Google 계정을 인증하고 현재 비밀번호를 입력하세요. 이전 연결은 해제되고 다른 기기에서 로그아웃돼요."
    : resetting ? "연결된 Google 계정으로 본인 확인 후 새 비밀번호를 설정하세요. 모든 기기에서 로그아웃돼요."
    : "변경 후 모든 기기에서 로그아웃해요. 새 비밀번호로 다시 로그인하세요.");
  $("manage-name").value = member ? user.name : "";
  fields("manage-passwords", !resetting && !googleDelete);
  fields("new-row", resetting || operation === "password");
  $("delete-method").hidden = !deleting || !user?.google || !user?.hasPassword || !googleAvailable();
  $("delete-method").textContent = t(googleDelete ? "비밀번호로 확인" : "Google로 본인 확인");
  $("delete-method").onclick = () => manage(operation, !googleDelete);
  $("manage-back").onclick = () => {
    $("manage").close();
    if (member) profile();
    else openAuth("login");
  };
  form.hidden = google;
  button.disabled = false;
  show("manage");
  if (google) {
    googleButton($("verify-google"), config.googleClientId, resetting ? "recover" : operation, check => {
      proof = check.proof;
      if (check.name) $("manage-name").value = check.name;
      verified("manage-verified", check, () => manage(operation,googleDelete));
      form.hidden = false;
      form.querySelector("input:not([disabled]):not([hidden]), button").focus();
    });
  } else $("current-password").focus();
  form.onsubmit = async event => {
    event.preventDefault();
    if (button.disabled || (google && !proof)) return;
    if (!$("new-row").hidden && $("new-password").value !== $("confirm-password").value) {
      error.textContent = t("비밀번호가 일치하지 않아요.");
      return $("confirm-password").focus();
    }
    const body = Object.fromEntries(new FormData(form));
    if (google) body.proof = proof;
    if (deleting && !await confirmAction(t("정말 탈퇴할까요?"), t("삭제한 계정과 전적은 복구할 수 없어요."), t("탈퇴하기"))) return;
    button.disabled = true;
    error.textContent = "";
    try {
      await api("auth/" + operation, body);
      $("manage").close();
      if (linking) {
        await loadSession();
        toast(t("Google 계정을 연결했어요."));
      } else {
        setting("room", null, true);
        updateUser(null);
        toast(t(deleting ? "회원 탈퇴가 완료됐어요." : "비밀번호를 변경했어요. 다시 로그인하세요."));
      }
    } catch (err) {
      if (err.code === "google_expired") manage(operation,googleDelete);
      error.textContent = err.message;
    } finally { button.disabled = false; }
  };
}
$("forgot-password").onclick = $("reset-password").onclick = () => manage("reset");
$("link-google").onclick = () => manage("link");
$("change-password").onclick = () => manage("password");
$("delete-account").onclick = () => manage("delete", !config.user.hasPassword);
$("logout").onclick = async () => {
  try {
    await api("auth/logout", {});
    setting("room", null, true);
    $("profile").close();
    updateUser(null);
    toast(t("로그아웃했어요."));
  } catch (err) { $("profile-name").textContent = err.message; }
};
$("customize").onclick = async () => {
  try {
    if (!config) await loadSession();
    const user = config.user;
    customize(user?.avatar, isMember(), async avatar => {
      if (!user) return;
      await api("auth/avatar", {avatar});
      user.avatar = avatar;
    });
  } catch (err) { toast(err.message); }
};

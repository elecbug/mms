import {customize, displayAvatar, guestAvatar, guestWardrobe} from "./closet.js";
import {renderStats} from "./stats.js";
import {$, api, confirmAction, discardAccountResponses, el, setting, show, toast} from "./ui.js";
import {browserLanguage, language, localLanguage, preference, saveLocalLanguage, t, useLanguage} from "./i18n.js";
import {googleButton, stopGoogle} from "./google.js";
import {setupInbox} from "./inbox.js";
import {setupModeration} from "./moderation.js";

export let config;
let guestLanguage = localLanguage();
const inLobby = () => $("room").hidden;
const isMember = () => !!config?.user && !config.user.guest;
const googleAvailable = () => !!config?.googleClientId;

function updateLabels() {
  if (!config) return;
  const user = config.user;
  $("account-caption").textContent = isMember() ? t("계정 관리") : "";
  $("account-label").textContent = isMember() ? user.name : t("로그인");
  $("nickname").hidden = isMember();
  $("nickname-text").textContent = user?.guest ? t("게스트 · {name}", user) : t("게스트 닉네임 설정");
  $("normal-rule").textContent = t("−{minePenalty}점 · {stunSeconds}초 행동 불능", config);
  $("normal-guide").textContent = t("일반에서는 지뢰를 밟으면 {minePenalty}점이 깎이고 {stunSeconds}초간 칸을 열거나 표시할 수 없어요. 상대는 계속 플레이해요. 밟은 지뢰는 내 화면에만 보이며 깃발처럼 계산해요. 점수는 음수가 될 수 있어요.", config);
  $("stun-hit").textContent = t("지뢰 폭발 · −{minePenalty}점", config);
  $("stun-bar").max = config.stunSeconds * 1000;
  $("score-rule").textContent = t("아무도 안전한 칸을 열지 않는 동안 초당 {scoreRate}점씩 쌓여요. 다음에 안전한 칸을 열면 보너스와 칸당 {cellBonus}점을 받아요. 연속으로 열면 보너스에 최대 1.5배가 적용돼요.", config);
  $("idle-rule").textContent = t("하드코어에서는 {idleSeconds}초 동안 아무도 안전한 칸을 열지 않으면 한 칸이 자동으로 열리고 보너스와 콤보가 초기화돼요. 두 모드 모두 연결이 끊긴 후 {graceSeconds}초 안에 돌아오지 않으면 탈락할 수 있어요.", config);
}
window.addEventListener("mms-language", updateLabels);

function clearAccount() {
  discardAccountResponses();
  setupInbox(false);
  setupModeration(false);
  stopGoogle();
  for (const id of ["confirm","manage","auth","gifts","shop","customizer","profile","languages"]) {
    $(id).close("cancel");
  }
  $("account-id").value = $("gift-name").value = "";
  $("admin-badge").hidden = true;
  $("gift-form").hidden = $("cat-gifts").hidden = true;
  $("cat-coins").hidden = $("shop-wallet").hidden = true;
  $("coin-balance").textContent = $("shop-balance").textContent = "";
  for (const id of ["profile-name","profile-cat","login-id-value","history","score-trend","score-rows","gift-list","gift-status","cat-options",
    "cat-preview","cat-look","shop-preview","shop-items","shop-hint","shop-error","confirm-text","total-games","summary","average-score","best-score","lowest-score","total-score",
    "score-coverage","play-count","average-opened","average-mines","average-duration","recent-average","trend-value","link-status","link-info"]) {
    $(id).replaceChildren();
  }
  for (const node of document.querySelectorAll("#stats-rewards :is(ul, .reward-details > *)")) node.replaceChildren();
  for (const meter of document.querySelectorAll("#stats-rewards progress")) {
    meter.removeAttribute("value");
    meter.removeAttribute("max");
  }
}

function updateUser(user, settings = config) {
  if (config?.user && !user) clearAccount();
  config = settings;
  config.user = user;
  displayAvatar(user?.avatar || guestAvatar());
  useLanguage(isMember() ? user.language : guestLanguage);
  setupInbox(isMember());
  updateLabels();
}
export async function loadSession() {
  const next = await api("auth/session");
  updateUser(next.user, next);
}
window.addEventListener("mms-session-changed", () => {
  if (config?.user) updateUser(null);
  else clearAccount();
  config = undefined;
});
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
  invite: ["회원가입", "인증한 Google 계정으로 가입하려면 초대 코드를 입력하세요.", "가입 완료"],
  "link-login": ["기존 아이디에 Google 추가", "연결할 Google 계정을 인증한 뒤 기존 아이디와 현재 비밀번호를 입력하세요. 다른 기기에서는 로그아웃돼요.", "연결하고 로그인"],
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

function openAuth(mode, initial = "", googleCheck = null) {
  if (!inLobby()) return toast(t("계정은 로비에서 변경할 수 있어요."));
  clearAuth();
  const [title, sub, label] = authLabels[mode];
  const login = mode === "login", linking = mode === "link-login", invite = mode === "invite";
  const form = $("auth-form"), error = $("auth-error");
  $("auth-title").textContent = t(title);
  $("auth-sub").textContent = t(sub);
  if (login && googleAvailable()) {
    $("auth-sub").textContent = t(config.signupMode === "closed" ? "현재는 기존 회원만 로그인할 수 있어요." :
      config.signupMode === "invite" ? "신규 가입은 Google 인증과 초대 코드가 필요해요. 아이디와 비밀번호는 가입 후 설정할 수 있어요." :
      "처음 Google로 로그인하면 자동 닉네임으로 가입돼요. 아이디와 비밀번호는 나중에 설정할 수 있어요.");
  }
  $("auth-submit").textContent = t(label);
  $("auth-submit").disabled = false;
  error.textContent = "";
  form.hidden = linking && !googleCheck;
  $("name-label").textContent = t(mode === "guest" ? "닉네임" : "로그인 아이디 (닉네임)");
  $("name").value = initial;
  fields("name-row", !invite);
  fields("password-row", login || linking);
  fields("invite-row", invite);
  // Keep the existing-account option beside Google before a first sign-in
  // can create a separate account. Other views use it as a back button.
  const change = $("switch-auth");
  if (login) $("google").after(change);
  else $("forgot-password").before(change);
  change.hidden = mode === "guest" || !googleAvailable();
  change.textContent = t(login ? "기존 아이디에 Google 추가" : "로그인으로 돌아가기");
  change.onclick = () => openAuth(login ? "link-login" : "login", $("name").value);
  $("or-password").hidden = $("forgot-password").hidden = !login || !googleAvailable();
  $("auth-unavailable").hidden = !login || googleAvailable();
  show("auth");

  async function submit(action, data) {
    if ($("auth-submit").disabled) return;
    $("auth-submit").disabled = change.disabled = $("forgot-password").disabled = true;
    error.textContent = "";
    try {
      const user = await api("auth/" + action, data);
      updateUser(user);
      setting("room", null, true);
      $("auth").close();
      toast(t(linking ? "Google 계정을 연결했어요." : user.guest ? "닉네임을 저장했어요." : "{name} 님, 반가워요!", user));
    } catch (err) {
      if (login && action === "continue") throw err;
      if (err.code === "google_expired" && (invite || linking)) openAuth(linking ? "link-login" : "login", $("name").value);
      error.textContent = err.message;
    } finally {
      $("auth-submit").disabled = change.disabled = $("forgot-password").disabled = false;
    }
  }
  function continueWithGoogle(check, code) {
    const data = {proof:check.proof};
    if (check.newAccount) Object.assign(data, {
      invite:code, language:preference, avatar:config.user?.avatar || guestAvatar(), wardrobe:guestWardrobe()
    });
    return submit("continue", data);
  }
  if (googleCheck) {
    verified("auth-verified", googleCheck, () => openAuth(linking ? "link-login" : "login", $("name").value));
  } else if (linking) {
    // This explicit path can only add Google to a password-only account.
    googleButton($("google"), config.googleClientId, "login", check => {
      if (!check.unlinked) throw new Error(t("이미 다른 회원에게 연결된 Google 계정이에요."));
      openAuth("link-login", $("name").value, check);
    });
  } else if (login && googleAvailable()) {
    googleButton($("google"), config.googleClientId, "continue", check => {
      if (check.newAccount && config.signupMode === "invite") return openAuth("invite", "", check);
      return continueWithGoogle(check);
    });
  }
  if (invite) $("invite-input").focus();
  else if (!form.hidden && (!login || !googleAvailable())) $("name").focus();
  form.onsubmit = e => {
    e.preventDefault();
    if (form.hidden) return;
    if (invite) return continueWithGoogle(googleCheck, $("invite-input").value);
    const data = Object.fromEntries(new FormData(form));
    if (linking) data.proof = googleCheck.proof;
    if (mode === "guest") Object.assign(data, {language, avatar:config.user?.avatar || guestAvatar()});
    submit(mode, data);
  };
}

async function profile(panel = "overview") {
  try {
    if (!config) await loadSession();
    if (!isMember()) return openAuth("login");
    const stats = await api("profile");
    const user = config.user;
    $("account-id").value = stats.accountId;
    $("admin-badge").hidden = !stats.admin;
    setupModeration(stats.admin);
    $("copy-status").textContent = "";
    $("account-tab").hidden = !inLobby();
    $("link-status").textContent = t(user.google ? "Google 연결됨" : "Google 미연결");
    $("link-google").textContent = t(user.google ? "계정 교체" : "Google 계정 추가");
    $("link-google").hidden = !user.hasPassword || !googleAvailable();
    $("setup-login").hidden = !user.google || user.hasPassword || !googleAvailable();
    $("login-id").hidden = !user.hasPassword;
    $("login-id-value").textContent = user.hasPassword ? user.name : "";
    const hint = !googleAvailable() ? "현재 서버에서 Google 인증을 사용할 수 없어요." :
      !user.google ? "Google 계정을 추가하면 기존 전적과 설정을 유지하고 Google로 로그인하거나 비밀번호를 재설정할 수 있어요." :
      !user.hasPassword ? "지금은 Google로 로그인할 수 있어요. 아이디와 비밀번호를 추가하면 두 가지 방법으로 로그인할 수 있어요." : "";
    $("link-info").textContent = t(hint);
    $("link-info").hidden = !hint;
    $("profile-actions").classList.toggle("unlinked", !user.google);
    $("change-password").hidden = !user.hasPassword;
    $("reset-password").hidden = !googleAvailable() || !user.google || !user.hasPassword;
    $("delete-account").hidden = !user.hasPassword && !googleAvailable();
    renderStats(stats, user, inLobby() ? panel : "overview");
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
$("record").onclick = () => profile();
$("account").onclick = () => profile("profile-actions");
$("copy-account-id").onclick = async () => {
  const input = $("account-id");
  try {
    await navigator.clipboard.writeText(input.value);
    $("copy-status").textContent = t("계정 ID를 복사했어요.");
  } catch {
    input.focus();
    input.select();
    $("copy-status").textContent = t("선택한 계정 ID를 복사해 주세요.");
  }
};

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
  const setup = operation === "setup", google = setup || resetting || linking || googleDelete;
  const button = $("manage-submit"), form = $("manage-form"), error = $("manage-error");
  const title = deleting ? "회원 탈퇴" : linking ? (user.google ? "Google 계정 교체" : "Google 계정 연결") :
    setup ? "아이디·비밀번호 설정" : resetting ? "비밀번호 재설정" : "비밀번호 변경";
  let proof;
  button.textContent = $("manage-title").textContent = t(title);
  button.classList.toggle("danger", deleting);
  error.textContent = "";
  $("manage-text").textContent = t(deleting
    ? "계정과 내 전적이 영구 삭제돼요. 상대의 전적에 남은 닉네임과 진행 중인 방 정보는 유지될 수 있어요."
    : linking ? (user.google
      ? "연결할 Google 계정을 인증하고 현재 비밀번호를 입력하세요. 이전 연결은 해제되고 다른 기기에서 로그아웃돼요."
      : "추가할 Google 계정을 인증하고 현재 비밀번호를 입력하세요. 기존 전적과 설정은 유지되고 다른 기기에서는 로그아웃돼요.")
    : setup ? "이 계정에 연결된 Google 계정으로 본인 확인을 해 주세요."
    : resetting ? "연결된 Google 계정으로 본인 확인 후 새 비밀번호를 설정하세요. 모든 기기에서 로그아웃돼요."
    : "변경 후 모든 기기에서 로그아웃해요. 새 비밀번호로 다시 로그인하세요.");
  $("manage-name").value = member ? user.name : "";
  $("manage-name").disabled = setup;
  fields("setup-name-row", setup);
  if (setup) $("setup-name").value = user.name;
  fields("manage-passwords", !setup && !resetting && !googleDelete);
  fields("new-row", setup || resetting || operation === "password");
  $("delete-method").hidden = !deleting || !user?.google || !user?.hasPassword || !googleAvailable();
  $("delete-method").textContent = t(googleDelete ? "비밀번호로 확인" : "Google로 본인 확인");
  $("delete-method").onclick = () => manage(operation, !googleDelete);
  $("manage-back").onclick = () => {
    $("manage").close();
    if (member) profile("profile-actions");
    else openAuth("login");
  };
  form.hidden = google;
  button.disabled = false;
  show("manage");
  if (google) {
    googleButton($("verify-google"), config.googleClientId, resetting ? "recover" : operation, check => {
      proof = check.proof;
      if (check.name) $("manage-name").value = check.name;
      if (setup) $("manage-text").textContent = t("아이디는 한 번만 정할 수 있고 닉네임으로 공개돼요. 저장하면 다른 기기에서 로그아웃돼요.");
      verified("manage-verified", setup ? {email:check.email} : check, () => manage(operation,googleDelete));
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
      const result = await api("auth/" + operation, body);
      $("manage").close();
      if (setup || linking) {
        if (setup) updateUser(result);
        else await loadSession();
        await profile("profile-actions");
        toast(t(setup ? "아이디와 비밀번호를 설정했어요." : "Google 계정을 연결했어요."));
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
$("setup-login").onclick = () => manage("setup");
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
let loadingOutfit = false;
async function dressUp(initial) {
  if (loadingOutfit) return;
  loadingOutfit = true;
  try {
    if (!config) await loadSession();
    const user = config.user;
    const profile = isMember() ? await api("profile") : null;
    if (!inLobby() || document.querySelector("dialog[open]")) return;
    customize(user, profile, async (avatar, wardrobe) => {
      if (!user) return;
      await api("auth/avatar", {avatar, wardrobe:isMember() ? wardrobe : undefined});
      config.user.avatar = avatar;
    }, initial, profile?.shop || config.shop);
  } catch (err) { toast(err.message); }
  finally { loadingOutfit = false; }
}
$("customize").onclick = () => dressUp("looks");
$("open-shop").onclick = () => dressUp("shop");
for (const [id,tab] of [["streak-outfit","head"],["wins-outfit","wins"],["wings-outfit","decorations"]]) {
  $(id).onclick = () => {
    $("profile").close();
    dressUp(tab);
  };
}

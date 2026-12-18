import {$, api, confirmAction, el, setting, show, toast} from "./ui.js";

export let config;
let method;
let googleToken;
let googleScript;
let dialogRun = 0;
const inLobby = () => $("room").hidden;
const isMember = () => config?.user && !config.user.guest;
const labels = {
  login: ["로그인", "계정에 대전 결과와 전적을 저장하세요.", "로그인"],
  signup: ["회원가입", "닉네임은 로그인과 게임에 함께 사용해요.", "회원가입"],
  google: ["Google로 가입", "대전에서 사용할 닉네임을 정해 주세요.", "가입 완료"],
  guest: ["게스트 닉네임", "게스트는 전적이 저장되지 않아요.", "닉네임 저장"]
};

function updateUser(user) {
  config.user = user;
  $("account-label").textContent = isMember() ? user.name : "로그인";
  $("nickname").hidden = !!isMember();
  $("nickname-text").textContent = user?.guest ? "게스트 · " + user.name : "게스트 닉네임 설정";
}
export async function loadSession() {
  config = await api("auth/session");
  updateUser(config.user);
  $("normal-rule").textContent = `지뢰 −${config.minePenalty}점 · 계속 진행`;
  $("normal-guide").textContent = `일반에서는 지뢰를 밟으면 ${config.minePenalty}점이 깎이고 나만 그 칸이 막혀요. 확인한 지뢰는 내 화면에만 보이며 깃발처럼 계산해요. 점수는 음수가 될 수 있어요.`;
  $("score-rule").textContent = `아무도 안전한 칸을 열지 않는 동안 초당 ${config.scoreRate}점씩 쌓여요. 다음에 안전한 칸을 열면 보너스와 칸당 ${config.cellBonus}점을 받아요. 연속으로 열면 보너스에 최대 1.5배가 적용돼요.`;
  $("idle-rule").textContent = `하드코어에서는 ${config.idleSeconds}초 동안 아무도 안전한 칸을 열지 않으면 한 칸이 자동으로 열리고 보너스와 콤보가 초기화돼요. 두 모드 모두 연결이 끊긴 후 ${config.graceSeconds}초 안에 돌아오지 않으면 탈락할 수 있어요.`;
}
export async function ensurePlayer() {
  if (!config) await loadSession();
  if (!config.user) updateUser(await api("auth/guest", {}));
}

async function renderGoogle(run, target, error, callback) {
  if (!config.googleClientId) return;
  try {
    googleScript ||= new Promise((resolve, reject) => {
      const script = document.createElement("script");
      script.src = "https://accounts.google.com/gsi/client";
      script.onload = resolve;
      script.onerror = reject;
      document.head.append(script);
    });
    await googleScript;
    if (run !== dialogRun) return;
    const {nonce} = await api("auth/google-nonce", {});
    if (run !== dialogRun) return;
    window.google.accounts.id.initialize({
      client_id: config.googleClientId, nonce,
      callback: ({credential}) => {
        if (run !== dialogRun) return;
        callback(credential);
      }
    });
    target.hidden = false;
    window.google.accounts.id.renderButton(target, {
      type: "standard", size: "large", theme: "filled_black", locale: "ko", text: "continue_with"
    });
  } catch {
    googleScript = undefined;
    if (run === dialogRun) error.textContent = "Google 로그인 버튼을 불러오지 못했어요.";
  }
}

function openAuth(mode, initial = "") {
  if (!inLobby()) return toast("계정은 로비에서 변경할 수 있어요.");
  const run = ++dialogRun;
  method = mode;
  const signup = mode === "signup" || mode === "google";
  const password = mode === "login" || mode === "signup";
  if (mode !== "google") googleToken = undefined;
  const [title, sub, label] = labels[mode];
  $("auth-title").textContent = title;
  $("auth-sub").textContent = sub;
  $("auth-submit").textContent = label;
  $("auth-error").textContent = "";
  $("auth-form").reset();
  $("name").value = initial;
  $("password-row").hidden = $("password").disabled = !password;
  $("password").autocomplete = signup ? "new-password" : "current-password";
  $("password").minLength = signup ? 10 : 1;
  $("password").placeholder = signup ? "10~128자" : "비밀번호 입력";
  const invite = signup && config.signupMode === "invite";
  $("invite-row").hidden = $("invite-input").disabled = !invite;
  $("invite-input").required = invite;
  $("switch-auth").hidden = mode === "guest" || mode === "login" && config.signupMode === "closed";
  $("switch-auth").textContent = mode === "login" ? "새 계정 만들기" : "로그인으로 돌아가기";
  $("google").hidden = true;
  $("google").replaceChildren();
  show("auth");
  $("name").focus();
  if (password) renderGoogle(run, $("google"), $("auth-error"), credential => {
    googleToken = credential;
    submitAuth("google", {credential});
  });
}

async function submitAuth(mode, data) {
  if ($("auth-submit").disabled) return;
  $("auth-submit").disabled = $("switch-auth").disabled = true;
  $("auth-error").textContent = "";
  try {
    const user = await api("auth/" + mode, data);
    updateUser(user);
    setting("room", null, true);
    $("auth").close();
    toast(user.guest ? "닉네임을 저장했어요." : user.name + " 님, 반가워요!");
  } catch (err) {
    if (err.code === "google_signup") openAuth("google");
    else $("auth-error").textContent = err.message;
  } finally {
    $("auth-submit").disabled = $("switch-auth").disabled = false;
  }
}

$("auth").onclose = () => {
  ++dialogRun;
  googleToken = undefined;
  $("auth-form").reset();
  $("google").replaceChildren();
};
$("auth-form").onsubmit = e => {
  e.preventDefault();
  const data = Object.fromEntries(new FormData(e.currentTarget));
  if (method === "google") data.credential = googleToken;
  submitAuth(method, data);
};
$("switch-auth").onclick = () => openAuth(method === "login" ? "signup" : "login");

function renderStats(stats) {
  const total = stats.wins + stats.losses + stats.draws;
  const groups = [[stats.wins, "승"], [stats.losses, "패"], [stats.draws, "무"], [total ? Math.round(stats.wins * 100 / total) + "%" : "–", "승률"]];
  $("summary").replaceChildren(...groups.map(([value, label]) => {
    const item = el("div", label);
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
    const outcome = {win: "승리", loss: "패배", draw: "무승부"}[item.outcome];
    const date = new Date(item.at).toLocaleDateString("ko-KR", {month:"numeric", day:"numeric"});
    const detail = {resign:"기권", score:"점수", disconnect:"연결 종료", mine:"지뢰", draw:"동점", survival:"최후 생존"}[item.reason];
    const info = el("span", (item.gameMode === "normal" ? "일반" : "하드코어") + " · " + (item.capacity || 2) + "인");
    info.append(el("small", "vs " + item.opponent));
    const score = item.capacity > 2 ? item.score.toFixed(1) + "점" : item.score.toFixed(1) + " : " + item.otherScore.toFixed(1);
    row.append(el("b", outcome, item.outcome), info, el("small", `${score} · ${detail} · ${date}`));
    history.append(row);
  }
}

async function profile() {
  try {
    if (!config) await loadSession();
    if (!isMember()) return openAuth("login");
    const stats = await api("profile");
    $("profile-name").textContent = config.user.name + " · 최고 점수 " + stats.bestScore.toFixed(1);
    $("profile-actions").hidden = !inLobby();
    $("change-password").hidden = config.user.google;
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
function manage(operation) {
  $("profile").close();
  const deleting = operation === "delete";
  const google = config.user.google;
  const run = ++dialogRun;
  const button = $("manage-submit");
  button.textContent = $("manage-title").textContent = deleting ? "회원 탈퇴" : "비밀번호 변경";
  button.classList.toggle("danger", deleting);
  $("manage-error").textContent = "";
  $("manage-text").textContent = deleting
    ? "계정과 내 전적이 영구 삭제돼요. 상대의 전적에 남은 닉네임과 진행 중인 방 정보는 유지될 수 있어요."
    : "변경 후 모든 기기에서 로그아웃해요. 새 비밀번호로 다시 로그인하세요.";
  $("new-row").hidden = $("new-password").disabled = deleting;
  $("manage-passwords").hidden = $("current-password").disabled = google;
  $("verify-google").hidden = !google;
  button.disabled = google;
  if (google) {
    $("manage-text").textContent += " 계속하려면 같은 Google 계정으로 본인 확인을 해 주세요.";
    renderGoogle(run, $("verify-google"), $("manage-error"), credential => {
      googleToken = credential;
      button.disabled = false;
    });
  }
  show("manage");
  $("manage-form").onsubmit = async event => {
    event.preventDefault();
    const body = Object.fromEntries(new FormData(event.currentTarget));
    if (google) body.credential = googleToken;
    if (deleting && !await confirmAction("정말 탈퇴할까요?", "삭제한 계정과 전적은 복구할 수 없어요.", "탈퇴하기")) return;
    button.disabled = true;
    try {
      await api("auth/" + operation, body);
      $("manage").close();
      updateUser(null);
      setting("room", null, true);
      toast(deleting ? "회원 탈퇴가 완료됐어요." : "비밀번호를 변경했어요. 다시 로그인하세요.");
    } catch (err) {
      $("manage-error").textContent = err.message;
    } finally { button.disabled = false; }
  };
}
$("manage").onclose = () => {
  ++dialogRun;
  googleToken = undefined;
  $("verify-google").replaceChildren();
  $("manage-form").reset();
};
$("change-password").onclick = () => manage("password");
$("delete-account").onclick = () => manage("delete");
$("logout").onclick = async () => {
  try {
    await api("auth/logout", {});
    setting("room", null, true);
    $("profile").close();
    updateUser(null);
    toast("로그아웃했어요.");
  } catch (err) { $("profile-name").textContent = err.message; }
};

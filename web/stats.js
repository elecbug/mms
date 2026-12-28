import {avatar, liveAvatar} from "./avatar.js";
import {owns, parts, scoreWings, winRewards} from "./cat-catalog.js";
import {icon} from "./icons.js";
import {language, levels, matchCoins, t} from "./i18n.js";
import {$, el, picture} from "./ui.js";

const modes = {normal:"일반", hardcore:"하드코어"};
const types = {quick:"빠른 대전", create:"친구 대전"};
const outcomes = {win:"승리", loss:"패배", draw:"무승부"};
const reasons = {resign:"기권", score:"점수", disconnect:"연결 종료", mine:"지뢰", draw:"동점", survival:"최후 생존"};
const categories = {
  byGameMode:modes, byCapacity:{2:"2인", 3:"3인", 4:"4인"},
  byLevel:levels, byRoomType:types, byOutcome:outcomes
};

const score = value => value == null ? "–" : (value || 0).toLocaleString(language, {
  minimumFractionDigits:1, maximumFractionDigits:1
});
const ratio = (value, games) => games ? Math.round(value * 100 / games) + "%" : "–";
const count = n => t(n === 1 ? "1경기" : "{n}경기", {n:n.toLocaleString(language)});
function duration(ms) {
  const seconds = Math.round(ms / 1000);
  return Math.floor(seconds / 60) + ":" + String(seconds % 60).padStart(2, "0");
}

function overview(stats, withAI) {
  const {scores, playGames, playTotals} = stats;
  const {wins, losses, draws, bestScore} = withAI ? scores : stats;
  const total = wins + losses + draws;
  $("total-games").textContent = total.toLocaleString(language);
  const groups = [[wins,"승"], [losses,"패"], [draws,"무"], [ratio(wins,total),"승률"]];
  $("summary").replaceChildren(...groups.map(([value, label]) => {
    const item = el("div", t(label));
    item.prepend(el("b", value.toLocaleString(language)));
    return item;
  }));

  // Old accounts may have more lifetime results than retained scores.
  $("average-score").textContent = score(scores.games ? scores.averageScore : null);
  $("best-score").textContent = score(total ? bestScore : null);
  $("lowest-score").textContent = score(scores.games ? scores.lowestScore : null);
  $("total-score").textContent = score(scores.games ? scores.totalScore : null);
  $("score-coverage").hidden = scores.games === total;
  $("score-coverage").textContent = t("승패와 최고점은 전체 기준이에요. 나머지 점수 통계는 기록이 남은 {games} 기준이에요.", {games:count(scores.games)});
  $("breakdown").hidden = !scores.games;
  $("play-averages").hidden = !playGames;
  if (playGames) {
    $("play-count").textContent = t("{games} 기준", {games:count(playGames)});
    $("average-opened").textContent = score(playTotals.openedSafe / playGames);
    $("average-mines").textContent = score(playTotals.mineHits / playGames);
    $("average-duration").textContent = duration(playTotals.durationMs / playGames);
  }
}

function setupLabel(key) {
  const [mode, capacity, level] = key.split("/");
  const players = language === "en" ? capacity + "P" : t(categories.byCapacity[capacity]);
  const name = el("span", t(modes[mode]) + " · " + players);
  name.append(el("span", t(levels[level]), "setup-level"));
  return name;
}

function comparison(stats, button) {
  const group = button.dataset.group;
  const data = stats[group] || {};
  const labels = categories[group];
  // Show only played setups, with the most-played first.
  const keys = group === "byBotLevel" ? ["1","2","3","4","5"] : group === "bySetup"
    ? Object.keys(data).filter(key => key !== "unknown").sort((a, b) => data[b].games - data[a].games || a.localeCompare(b))
    : Object.keys(labels);
  const byResult = group === "byOutcome";
  $("score-table").dataset.field = group;
  $("group-label").textContent = button.textContent;
  $("rate-label").textContent = t(byResult ? "비중" : "승률");
  const rows = [];
  for (const key of [...keys, "unknown"]) {
    const entry = data[key];
    if (!entry && key === "unknown") continue;
    const row = el("tr");
    row.dataset.category = key;
    const label = el("th");
    label.append(key === "unknown" ? t("기록 없음") : group === "bySetup" ? setupLabel(key) :
      group === "byBotLevel" ? t("AI {n}단계", {n:key}) : t(labels[key]));
    label.scope = "row";
    const games = entry?.games || 0;
    label.append(el("small", count(games)));
    const percent = byResult ? ratio(games, stats.scores.games) : ratio(entry?.wins, games);
    row.append(label, el("td", percent), el("td", score(entry?.averageScore), "mean"),
      el("td", score(entry?.bestScore)), el("td", score(entry?.lowestScore)));
    rows.push(row);
  }
  $("score-rows").replaceChildren(...rows);
}

function matchRow(item) {
  const row = el("li");
  const mode = t(modes[item.gameMode] || "하드코어");
  const size = t((item.capacity || 2) + "인");
  const level = item.level && t(levels[item.level]);
  const when = new Date(item.at).toLocaleString(language, {month:"short", day:"numeric", hour:"2-digit", minute:"2-digit"});
  const reason = t(reasons[item.reason] || "점수");
  const badge = el("b", t(outcomes[item.outcome]), item.outcome);
  const info = el("div", [mode, size, level].filter(Boolean).join(" · "), "match-info");
  if (item.coinsEarned > 0) {
    const earned = el("span",matchCoins(item.outcome,item.coinsEarned),"match-coins");
    earned.prepend(picture("coin"));
    info.append(" ",earned);
  }
  if (item.botCount) {
    const bots = t(item.botCount === 1 ? "AI 1명" : "AI {n}명", {n:item.botCount});
    info.append(el("span", bots + " · Lv." + item.botLevel, "match-ai"));
  }
  info.append(el("small", "vs " + item.opponent));
  const points = item.capacity > 2 ? t("{score}점", {score:score(item.score)}) :
    score(item.score) + " : " + score(item.otherScore);
  const result = el("div", points, "match-score");
  result.append(el("small", [reason, item.roomType && t(types[item.roomType])].filter(Boolean).join(" · ")));
  const detail = el("small", when, "match-detail");
  if (item.play) {
    const details = t("연 칸 {openedSafe} · 지뢰 {mineHits} · {time}", {...item.play, time:duration(item.play.durationMs)});
    detail.append(el("span", details));
  }
  row.append(badge, info, result, detail);
  return row;
}

function history(matches) {
  const list = $("history");
  list.hidden = $("trend").hidden = !matches.length;
  const rows = matches.map(matchRow);
  list.replaceChildren(...rows);
  const chart = $("score-trend");
  chart.replaceChildren();
  if (!matches.length) return;
  const values = matches.map(m => m.score);
  const sum = values.reduce((n, value) => n + Math.round(value * 10), 0);
  const avg = Math.sign(sum) * Math.round(Math.abs(sum) / matches.length) / 10 || 0;
  $("history-title").textContent = matches.length === 1 ? t("최근 한 경기") : t("최근 {games}", {games:count(matches.length)});
  $("recent-average").textContent = t("평균 {score}점", {score:score(avg)});

  // The chart reads left to right. The most recent row is first in the list.
  // Keep zero visible even if all the scores are negative or equal.
  const high = Math.max(0, ...values), low = Math.min(0, ...values);
  const scale = 88 / (high - low || 1);
  const zero = 6 - low * scale;
  chart.style.setProperty("--zero", zero + "%");
  function select(index, focusRow) {
    for (const [i, row] of rows.entries()) row.classList.toggle("selected", i === index);
    for (const bar of chart.children) bar.setAttribute("aria-pressed", String(Number(bar.dataset.index) === index));
    const match = matches[index];
    $("trend-value").textContent = t(outcomes[match.outcome]) + " · " + t("{score}점", {score:score(match.score)});
    if (focusRow) list.scrollTop = rows[index].offsetTop - (list.clientHeight - rows[index].offsetHeight) / 2;
  }
  matches.forEach((item, index) => {
    const bar = el("button", undefined, item.outcome);
    bar.type = "button";
    bar.dataset.index = index;
    bar.title = [new Date(item.at).toLocaleString(language), t(outcomes[item.outcome]), t("{score}점", {score:score(item.score)})].join(" · ");
    bar.setAttribute("aria-label", bar.title);
    const fill = el("span");
    fill.style.height = Math.abs(item.score) * scale + "%";
    if (item.score < 0) fill.className = "negative";
    if (item.score === 0) fill.className = "zero";
    bar.append(fill);
    bar.onclick = () => select(index, true);
    chart.prepend(bar);
  });
  select(0, false);
}

const milestones = {
  streak:[{id:"quick10",part:"head",value:"trophy",threshold:10}],
  wins:winRewards.map(reward => ({...reward,threshold:reward.wins})),
  wings:Object.entries(scoreWings).map(([value,threshold]) => ({
    id:"decoration:"+value,part:"decoration",value,threshold
  }))
};
const rewardStates = {
  locked:["잠김","lock"], available:["착용 가능","check"],
  gift:["관리자 선물","gift"], admin:["관리자 권한","shield"]
};

function rewardStatus(stats, {id,part,value,threshold}) {
  // Win rewards stay in inventory after a streak ends. Wings depend on
  // the current total, unless the player received them as a gift.
  if (owns(stats,id)) return stats.inventory[id].gift ? "gift" : "available";
  if (part === "decoration" && stats.decorations.includes(value) && stats.scores.totalScore >= threshold) return "available";
  return stats.admin ? "admin" : "locked";
}

function rewardProgress(stats,user) {
  const streak = stats.quickStreak || 0, best = stats.bestQuickStreak || 0;
  const wins = stats.byRoomType?.quick?.wins || 0, total = stats.scores.totalScore ?? 0;
  const number = n => n.toLocaleString(language,{maximumFractionDigits:1});
  const winCount = n => t(n === 1 ? "1승" : "{n}승",{n:number(n)});
  const points = n => t("{score}점",{score:number(n)});
  const {fur,mark,mood,lens} = user.avatar || {};
  function group(key, current, summary, amount) {
    let next, gifts = 0;
    const items = milestones[key].map(reward => {
      const {id,part,value,threshold} = reward;
      const name = t(id === "quick10" ? "금빛 #1 트로피" : parts[part][value]);
      const status = rewardStatus(stats,reward);
      if (status === "locked" && !next) next = {name,threshold};
      if (status === "gift") gifts++;

      const item = el("li");
      item.dataset.reward = id;
      if (part === "decoration") item.dataset.wing = value;
      item.dataset.status = status;
      const [label,symbol] = rewardStates[status];
      const badge = el("span",t(label));
      const glyph = el("i");
      icon(glyph,symbol);
      badge.prepend(glyph);
      const goal = key === "streak" ? t("{n}연승",{n:threshold}) : amount(threshold);
      item.append(avatar({fur,mark,mood,lens,head:"bare",[part]:value}),el("b",name),el("small",goal),badge);
      return item;
    });
    $(key+"-list").replaceChildren(...items);
    $(key+"-summary").textContent = summary;
    $(key+"-outfit").hidden = $("account-tab").hidden;
    const meter = $(key+"-meter"), target = $(key+"-target");
    meter.hidden = !next;
    if (next) {
      meter.max = next.threshold;
      meter.value = Math.max(0,current);
      target.textContent = t("{name}까지 {amount} 남음",{
        name:next.name,amount:amount(next.threshold-current)
      });
    } else {
      target.textContent = gifts ? t("모두 착용 가능 · 선물 {n}개",{n:gifts}) : t("모두 착용 가능");
    }
  }
  group("streak",streak,t("현재 {current}연승 · 최고 {best}연승",{current:number(streak),best:number(best)}),winCount);
  group("wins",wins,t("누적 {wins}",{wins:winCount(wins)}),winCount);
  group("wings",total,t("누적 {score}점",{score:number(total)}),points);
}

export function renderStats(stats, user, initial) {
  $("profile-cat").replaceChildren(liveAvatar(user.avatar));
  $("profile-name").textContent = user.name;
  rewardProgress(stats,user);
  let current;
  const groups = [...document.querySelectorAll("#profile [data-group]")];
  function compare(selection) {
    for (const button of groups) button.setAttribute("aria-pressed", String(button === selection));
    comparison(current, selection);
  }
  for (const button of groups) button.onclick = () => compare(button);

  // Both stats panels share a filter. Keep AI history separate even on
  // accounts that have played only human matches.
  function showStats(withAI) {
    current = withAI ? stats.ai || {scores:{games:0, wins:0, losses:0, draws:0}} : stats;
    $("stats-human").setAttribute("aria-pressed", String(!withAI));
    $("stats-ai").setAttribute("aria-pressed", String(withAI));
    $("ai-stats-note").hidden = !withAI;
    $("stats-rewards").hidden = withAI;
    $("empty-history").textContent = t(withAI ? "AI 대전을 마치면 여기에 기록돼요." : "사람끼리 대전을 마치면 여기에 기록돼요.");
    $("empty-history").hidden = !!current.recent?.length;
    overview(current, withAI);
    history(current.recent || []);
    $("history").scrollTop = 0;
    const aiGroup = groups.find(button => button.dataset.group === "byBotLevel");
    aiGroup.hidden = !withAI;
    compare(groups.find(button => !button.hidden));
  }
  $("stats-human").onclick = () => showStats(false);
  $("stats-ai").onclick = () => showStats(true);
  showStats(false);

  const panels = [...document.querySelectorAll(".profile-menu button")];
  function showPanel(panel) {
    for (const button of panels) {
      const id = button.getAttribute("aria-controls");
      $(id).hidden = id !== panel;
      button.setAttribute("aria-pressed", String(id === panel));
    }
    $("stats-filter").hidden = panel === "profile-actions";
    $("empty-history").hidden = panel === "profile-actions" || !!current.recent?.length;
    $("profile").scrollTop = 0;
  }
  for (const button of panels) button.onclick = () => showPanel(button.getAttribute("aria-controls"));
  showPanel(initial);
}

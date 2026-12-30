import {t} from "./i18n.js";
import {icon} from "./icons.js";
import {$, setting, show} from "./ui.js";
import {playEffect} from "./effects.js";
import {compose} from "./music.js";

const defaults = {effects:true, music:true, effectsVolume:70, musicVolume:22, style:"classic", track:"auto"};
function preferences() {
  const settings = {...defaults};
  try {
    const data = JSON.parse(setting("audio") || "{}");
    for (const key of ["effects","music"]) {
      if (typeof data[key] === "boolean") settings[key] = data[key];
      const volume = data[key+"Volume"];
      if (Number.isInteger(volume) && volume >= 0 && volume <= 100) settings[key+"Volume"] = volume;
    }
    if (["classic","arcade","bubble"].includes(data.style)) settings.style = data.style;
    if (["auto","terrace","orbit"].includes(data.track)) settings.track = data.track;
  } catch { /* Corrupt or unavailable storage falls back to the defaults. */ }
  return settings;
}

let settings = preferences();
// Keep the existing master mute independent from the two channel levels.
let muted = setting("muted") === "true";

const menu = $("sound"), dialog = $("sound-settings"), mute = $("audio-mute");
const previews = [...dialog.querySelectorAll("[data-cue]")];
const tracks = new Map();
let ctx, effects, music, current, pending, playing = false, activated = false;
let unavailable = !window.AudioContext, musicError = false;
const enabled = key => !muted && settings[key] && settings[key+"Volume"] > 0;
const selected = () => settings.track === "auto" ? (playing ? "orbit" : "terrace") : settings.track;

function status() {
  const name = t(selected() === "orbit" ? "별빛 순찰대" : "옥상 카페");
  const scene = settings.track === "auto" ? t(playing ? "대전과 연습" : "로비와 대기방") : t("재생 중");
  const text = unavailable ? t("이 브라우저에서는 소리를 재생할 수 없어요.") :
    muted ? t("전체 음소거 중") : !enabled("music") ? t("배경음악 꺼짐") :
    musicError ? t("배경음악을 재생할 수 없어요.") : scene + " · " + name;
  if ($("music-status").textContent !== text) $("music-status").textContent = text;
}

function display() {
  icon(menu.firstElementChild, enabled("effects") || enabled("music") ? "volume" : "mute");
  mute.setAttribute("aria-pressed",String(muted));
  for (const key of ["effects","music"]) {
    $(key+"-toggle").checked = settings[key];
    const volume = settings[key+"Volume"];
    $(key+"-volume").value = volume;
    $(key+"-level").value = volume + "%";
  }
  $("effect-style").value = settings.style;
  $("music-track").value = settings.track;
  for (const button of previews) button.disabled = !enabled("effects") || unavailable;
  status();
}

function fade(param,value,seconds = .012) {
  param.setTargetAtTime(value,ctx.currentTime,seconds);
}

function stopTrack(seconds) {
  if (!current) return;
  fade(current.gain.gain,0,seconds);
  current.source.stop(ctx.currentTime + 5*seconds);
  current = null;
}

async function updateTrack() {
  if (!enabled("music")) {
    pending = null;
    stopTrack(.012);
    return;
  }
  const id = selected();
  if (current?.id === id) {
    pending = null;
    return;
  }
  if (pending === id || document.hidden) return;
  pending = id;
  try {
    // Cache at most two renders. Recheck the selection after rendering so a
    // slow render never starts playing over a newer choice or after mute.
    if (!tracks.has(id)) tracks.set(id,compose(id));
    const buffer = await tracks.get(id);
    if (pending !== id || !enabled("music") || selected() !== id || document.hidden) return;
    const source = ctx.createBufferSource(), gain = ctx.createGain();
    source.buffer = buffer;
    source.loop = true;
    source.connect(gain).connect(music);
    gain.gain.value = 0;
    source.start();
    fade(gain.gain,1,current ? .15 : .05);
    stopTrack(.12);
    current = {source,gain,id};
    musicError = false;
  } catch {
    tracks.delete(id);
    if (pending === id) {
      stopTrack(.05);
      musicError = true;
    }
  } finally {
    if (pending === id) pending = null;
    status();
  }
}

function apply() {
  if (!activated || unavailable || document.hidden) return;
  if (!ctx && !enabled("effects") && !enabled("music")) return;
  try {
    if (!ctx) {
      ctx = new AudioContext();
      effects = ctx.createGain();
      music = ctx.createGain();
      effects.gain.value = music.gain.value = 0;
      effects.connect(ctx.destination);
      music.connect(ctx.destination);
    }
    if (ctx.state !== "running") ctx.resume().catch(() => {});
    fade(effects.gain,enabled("effects") ? settings.effectsVolume/100 : 0);
    fade(music.gain,enabled("music") ? settings.musicVolume/100 : 0);
    updateTrack();
  } catch {
    unavailable = true;
    display();
  }
}

export function sound(kind) {
  if (!ctx || unavailable || document.hidden || !enabled("effects")) return;
  try { playEffect(ctx,effects,settings.style,kind); }
  catch { /* Sound must never interrupt a game action. */ }
}

export function matchMusic(active) {
  if (playing === active) return;
  playing = active;
  if (settings.track === "auto") {
    status();
    apply();
  }
}

// Never create or resume audio on page load or an automatic room reconnect.
// A later gesture may be needed after the OS interrupts an audio session.
function unlock(event) {
  if (!event.isTrusted || (activated && ctx?.state === "running")) return;
  activated = true;
  apply();
}
for (const event of ["pointerdown","keydown","click"]) document.addEventListener(event,unlock,true);

function buttonCue(button) {
  if (button.matches('details[open] > summary, [aria-expanded="true"], [data-close], [value="cancel"]') ||
      button.matches('[id$="-back"], [id$="-dismiss"], #back, #leave, #home')) return "close";
  if (button.matches('summary, [aria-expanded="false"], [aria-haspopup="dialog"]')) return "open";
  if (button.matches(".primary, #join-any, #switch-any, #chat-send")) return "confirm";
  if (button.matches('[aria-pressed], [role="switch"], [data-tab], .look-card, .perk-card')) return "select";
  return "click";
}

// Capture before a handler closes a dialog, replaces a tab or disables a
// submit button. One click covers mouse, touch and keyboard activation.
document.addEventListener("click", event => {
  if (!event.isTrusted || event.button !== 0 || !(event.target instanceof Element)) return;
  const button = event.target.closest("button, summary, #home");
  if (!button || button.closest(':disabled, [aria-disabled="true"], [inert], #board')) return;
  // The map is a drag surface. Previews, mute/reset and claims play their
  // own sounds after applying the new settings or receiving a reward.
  if (button.matches("#map, [data-cue], #audio-mute, #audio-reset, .achievement-card")) return;
  if (button.id === "home" && !$("lobby").hidden) return;
  sound(buttonCue(button));
},true);

// Listen to the value change, so a label and its input don't both play.
document.addEventListener("change", event => {
  const field = event.target;
  if (!event.isTrusted || !field.matches('select, input[type="radio"], input[type="checkbox"]')) return;
  if (field.closest(':disabled, [aria-disabled="true"], [inert], #effects-toggle, #effect-style')) return;
  sound("select");
},true);

document.addEventListener("visibilitychange",() => {
  if (document.hidden) ctx?.suspend().catch(() => {});
  else apply();
});
window.addEventListener("mms-language",status);
window.addEventListener("storage", event => {
  if (event.key !== "mms:audio" && event.key !== "mms:muted") return;
  settings = preferences();
  muted = setting("muted") === "true";
  display();
  apply();
});

function save() {
  setting("audio",JSON.stringify(settings));
  setting("muted",String(muted));
  display();
  apply();
}

menu.onclick = () => show(dialog.id);
mute.onclick = () => {
  muted = !muted;
  save();
  sound("click");
};
$("audio-reset").onclick = () => {
  settings = {...defaults};
  muted = false;
  save();
  sound("click");
};
for (const key of ["effects","music"]) {
  $(key+"-toggle").onchange = event => {
    settings[key] = event.target.checked;
    save();
    if (key === "effects") sound("click");
  };
  $(key+"-volume").oninput = event => {
    settings[key+"Volume"] = event.target.valueAsNumber;
    save();
  };
}
$("effects-volume").onchange = () => sound("reveal");
$("effect-style").onchange = event => {
  settings.style = event.target.value;
  save();
  sound("flag");
};
$("music-track").onchange = event => {
  settings.track = event.target.value;
  save();
};
for (const button of previews) button.onclick = () => sound(button.dataset.cue);
display();

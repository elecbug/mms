// Browser smoke test using disposable local servers. With a Firestore emulator,
// each player uses a separate process connected to an isolated demo project.
const assert = require("node:assert/strict");
const {execFileSync, spawn} = require("node:child_process");
const {randomBytes} = require("node:crypto");
const {once} = require("node:events");
const {mkdtempSync, rmSync} = require("node:fs");
const {createServer} = require("node:net");
const {tmpdir} = require("node:os");
const {join} = require("node:path");
const {setTimeout: delay} = require("node:timers/promises");
const {chromium} = require("playwright");

const tmp = mkdtempSync(join(tmpdir(), "mms-browser-"));
const bin = join(tmp, "mms");
const servers = [];
const project = "demo-mms-" + randomBytes(6).toString("hex");
const emulator = process.env.FIRESTORE_EMULATOR_HOST;
const errors = [];
const accessibility = process.env.MMS_A11Y === "1";
const audited = new Set();

async function startServer(previousBase, google = true) {
  let addr;
  if (previousBase) {
    addr = new URL(previousBase).host;
  } else {
    const port = createServer().listen(0, "127.0.0.1");
    await once(port, "listening");
    addr = "127.0.0.1:" + port.address().port;
    await new Promise(resolve => port.close(resolve));
  }
  const child = spawn(bin, ["-test.run=^TestBrowserServer$"], {
    cwd: tmp,
    env: {
      MMS_BROWSER_FIXTURE:"1", MMS_DB_PATH:join(tmp,google ? "test.db" : "guest.db"),
      MMS_GOOGLE_CLIENT_ID:google ? "123-test.apps.googleusercontent.com" : "",
      ADDR:addr, MMS_DB_BACKEND:emulator ? "firestore" : "file", GOOGLE_CLOUD_PROJECT:project,
      FIRESTORE_EMULATOR_HOST:emulator || "", IDLE_AFTER:"60"
    },
    stdio:"inherit"
  });
  servers.push(child);
  const base = "http://" + addr;
  for (let n=0;n<80;n++){
    if (child.exitCode !== null) throw Error("server failed");
    if (await fetch(base+"/healthz").then(r=>r.ok,()=>false)) return base;
    await delay(150);
  }
  throw Error("server startup timed out");
}

async function restartDuringPlay(a, b, flag, question) {
  // A terminated process cannot release seats. The replacement must be able to
  // resume the same game using only persisted data and the browser cookies.
  const base = new URL(a.url()).origin;
  const child = servers[0];
  const exited = once(child, "exit");
  const offline = a.waitForSelector("#connection:not(.online)");
  child.kill("SIGKILL");
  await Promise.all([offline, exited]);
  await startServer(base);
  for (const p of [a,b]) await p.waitForSelector("#connection.online");
  await a.waitForSelector(".cell.flag[data-i='"+flag+"']");
  await b.waitForSelector(".cell.question[data-i='"+question+"']");
  assert.equal(await a.locator(".cell.question").count(),0);
  assert.equal(await b.locator(".cell.flag").count(),0);
  assert.equal(await a.textContent("#invite-code"),await b.textContent("#invite-code"));
  console.log("PASS live server replacement and automatic reconnect");
}

// Simulate only the identity provider. The application still has to complete
// its real nonce, proof, signup, binding, password and session checks.
function fakeGoogle() {
  window.google = {accounts:{id:{
    initialize(config) { this.options = config; },
    renderButton(container, opts) {
      const button = document.createElement("button");
      button.id = "fixture-google";
      button.textContent = opts.locale === "ko" ? "Google로 계속하기" : "Continue with Google";
      button.type = "button";
      button.onclick = () => this.options.callback({
        credential:(window.parent.testSubject || "player") + "|" + this.options.nonce
      });
      container.append(button);
    }
  }}};
}
async function verify(p, subject = "player") {
  await p.evaluate(sub => window.testSubject = sub, subject);
  await p.frameLocator(".google-control iframe").locator("#fixture-google").click();
}

async function open(browser, base, mobile, locale = "ko-KR") {
  const p = await browser.newPage({locale, ...(mobile
    ? {isMobile:true, hasTouch:true, viewport:{width:390,height:844}}
    : {viewport:{width:1366,height:768}})});
  await p.route("https://accounts.google.com/gsi/client**", route => route.fulfill({
    contentType:"text/javascript", body:"("+fakeGoogle.toString()+")()"
  }));
  p.setDefaultTimeout(8000);
  if (accessibility) await p.addInitScript({path:require.resolve("axe-core/axe.min.js")});
  p.on("pageerror", e => errors.push(e.message));
  p.on("console", e => {if(e.type()==="error" && !e.text().includes("401"))errors.push(e.text())});
  await p.goto(base);
  await p.evaluate(() => document.fonts.ready);
  return p;
}

async function audit(p, name) {
  if (!accessibility || audited.has(name)) return;
  // Let the dialog entrance animation finish before testing text contrast.
  await p.evaluate(async ()=>{
    await Promise.allSettled(document.getAnimations().filter(a =>
      a.effect.getComputedTiming().endTime !== Infinity).map(a=>a.finished));
  });
  const failures = await p.evaluate(async ()=>{
    const report = await window.axe.run();
    return report.violations.map(v=>({id:v.id, targets:v.nodes.map(n=>n.target), help:v.help}));
  });
  assert.deepEqual(failures, [], name + " accessibility");
  audited.add(name);
}

async function fits(p) {
  const dimensions = await p.evaluate(()=>[document.documentElement.scrollWidth,window.innerWidth]);
  assert.equal(dimensions[1],p.viewportSize().width,"mobile page enlarged the viewport");
  assert.equal(dimensions[0],dimensions[1],"page scrolls horizontally");
}
async function login(p, signup, password) {
  await p.click("#account");
  await audit(p,"login");
  if (signup) {
    await p.click("#switch-auth");
    assert.ok(await p.isHidden("#auth-form"), "no signup before Google verification");
    await audit(p,"signup");
    await verify(p);
    await p.waitForSelector("#auth-verified");
    await audit(p,"verified signup");
    await p.fill("#repeat-password",password);
  }
  await p.fill("#name","테스트고양이");
  await p.fill("#password",password);
  await p.click("#auth-submit");
  await p.waitForSelector("#auth",{state:"hidden"});
  assert.equal(await p.textContent("#account-label"),"테스트고양이");
}


async function language(p, selection, expected = selection) {
  await p.click("#language");
  await audit(p,"language settings");
  await p.click('[data-language="'+selection+'"]');
  await p.waitForSelector("#languages",{state:"hidden"});
  await p.waitForSelector('html[lang="'+expected+'"]');
  assert.equal(await p.textContent("#language-label"),expected.toUpperCase());
}

async function customize(p, hat, glasses) {
  await p.click("#customize");
  await p.check('#hats input[value="'+hat+'"]');
  await p.check('#glasses input[value="'+glasses+'"]');
  const appearance = '.avatar[data-hat="'+hat+'"][data-glasses="'+glasses+'"]';
  await p.waitForSelector("#cat-preview " + appearance);
  assert.ok(await p.locator("#cat-preview use").evaluate(el => el.getBBox().width > 20), "empty cat sprite");
  await audit(p,"customize cat");
  await p.click("#cat-save");
  await p.waitForSelector("#customizer",{state:"hidden"});
  await p.waitForSelector("#cat-badge " + appearance);
}

async function preferences(browser, base, a, b) {
  const english = await open(browser,base,true,"en-GB");
  await english.setViewportSize({width:320,height:650});
  assert.equal(await english.getAttribute("html","lang"),"en");
  await fits(english);
  await audit(english,"English mobile lobby");
  await english.tap("#quick");
  await english.waitForSelector("#open-match");
  await audit(english,"English quick match");
  await english.tap("#join-any");
  await english.getByText("No open rooms right now.").waitFor();
  await english.keyboard.press("Escape");
  await language(english,"ko");
  await english.reload();
  await english.waitForSelector('html[lang="ko"]');
  await language(english,"auto","en");
  await english.context().close();
  assert.equal(await a.getAttribute("html","lang"),"ko");
  await customize(a,"rose","shades");
  await customize(b,"mint","round");
  await b.reload();
  await b.waitForSelector('#cat-badge [data-hat="mint"][data-glasses="round"]');
  await b.tap("#customize");
  await b.tap("#cat-reset");
  await b.waitForSelector('#cat-preview [data-hat=""][data-glasses=""]');
  await b.keyboard.press("Escape");
  assert.ok(await b.isVisible('#cat-badge [data-hat="mint"]'),"cancel saved a draft");
  console.log("PASS guest appearance, live preview, browser locale, override and empty queue");
}

async function cancelNavigation(p) {
  const dismissed = p.waitForEvent("dialog").then(async prompt => {
    assert.equal(prompt.type(),"beforeunload");
    await prompt.dismiss();
  });
  await Promise.all([dismissed,p.evaluate(() => location.reload())]);
  assert.ok(!p.isClosed());
  await p.waitForSelector("#connection.online");
}

async function play(a,b,secondBase) {
  await a.click("#create");
  await audit(a,"board settings");
  await a.click("#start");
  await a.waitForSelector("#ready");
  await audit(a,"waiting room");
  const code = await a.textContent("#invite-code");
  assert.match(code,/^[A-Z0-9]{6}$/);
  await b.goto(secondBase+"/?room="+code);
  await b.waitForSelector("#join-form");
  await audit(b,"join by code");
  assert.equal(await b.inputValue("#code"),code);
  await b.click("#join-form button");
  await a.waitForSelector('.rival.p2 [data-hat="mint"][data-glasses="round"]');
  await b.waitForSelector('.rival.p1 [data-hat="rose"][data-glasses="shades"]');
  await Promise.all([a.click("#ready"),b.click("#ready")]);
  for (const page of [a,b]){
    await page.waitForSelector("#arena .cell.start");
    assert.equal(await page.locator(".cell").count(),144);
    assert.ok(await page.locator(".cell.open").count()>=9);
    assert.ok(await page.isVisible(".cell.zero.start[data-i='78']"));
    assert.equal(await page.locator(".cell.mine").count(),0);
    await fits(page);
    await audit(page,page === a ? "desktop game" : "mobile game");
    assert.ok(await page.evaluate(()=>{
      const box=document.getElementById("viewport");
      return box.scrollHeight<=box.clientHeight+1 && box.scrollWidth<=box.clientWidth+1;
    }),"12×12 board clipped");
  }
  await b.waitForSelector('#players .p1 [data-hat="rose"][data-glasses="shades"]');
  await a.waitForSelector('#players .p2 [data-hat="mint"][data-glasses="round"]');
  await cancelNavigation(a);
  await a.dblclick(".cell.zero.start[data-i='78']");
  await a.getByText("더 펼칠 수 있는 빈칸이 없어요.").waitFor();
  await b.tap(".cell.zero.start[data-i='78']");
  await b.tap(".cell.zero.start[data-i='78']");
  await b.getByText("더 펼칠 수 있는 빈칸이 없어요.").waitFor();
  const closed = await a.locator(".cell:not(.open)").evaluateAll(nodes=>nodes.map(n=>Number(n.dataset.i)));
  const flag = closed[0], question = closed.find(i=>i!==flag && i%12!==0);
  await a.click(".cell[data-i='"+flag+"']",{button:"right"});
  await a.waitForSelector(".cell.flag");
  await b.tap('[data-tool="question"]');
  await b.tap(".cell[data-i='"+question+"']");
  await b.waitForSelector(".cell.question");
  assert.equal(await b.locator(".cell.flag").count(),0);
  assert.equal(await a.locator(".cell.question").count(),0);
  await language(b,"en");
  assert.ok(await b.isVisible(".cell.question"));
  assert.match(await b.textContent("#room-title"),/Normal/);
  await b.tap('[data-tool="reveal"]');
  await b.tap(".cell.zero.start[data-i='78']");
  await b.tap(".cell.zero.start[data-i='78']");
  await b.getByText("No more tiles to open here.").waitFor();
  await language(b,"auto","ko");
  await restartDuringPlay(a,b,flag,question);
  await a.reload();
  await a.waitForSelector(".cell.flag");
  await a.focus(".cell[data-i='"+(question-1)+"']");
  await a.keyboard.press("ArrowRight");
  await a.keyboard.press("f");
  await a.waitForSelector(".cell.flag[data-i='"+question+"']");
  await b.tap("#zoom");
  assert.ok(await b.evaluate(()=>{
    const box=document.getElementById("viewport");
    return box.scrollWidth>box.clientWidth;
  }));
  await b.tap("#zoom");
  await b.tap("#resign");
  await audit(b,"resign");
  await b.tap("#confirm-submit");
  await a.waitForSelector("#result-title.win");
  await b.waitForSelector("#result-title.loss");
  await audit(b,"mobile result");
  await audit(a,"desktop result");
  assert.equal(await a.locator(".cell.mine").count(),25);
  await a.click("#rematch");
  await b.click("#rematch");
  await a.waitForSelector("#result",{state:"hidden"});
  assert.equal(await a.locator(".cell.flag").count(),0);
  await a.click("#leave");
  await a.click("#confirm-submit");
  await a.waitForSelector("#lobby");
  await b.waitForSelector("#result-title.win");
  await b.click("#back");
  await b.waitForSelector("#lobby");
  console.log("PASS invitation, ready, private marks, reconnect, touch, keyboard, resign, rematch");
}

async function practice(p) {
  await p.click("#practice");
  await p.click("#start");
  await p.waitForSelector(".cell");
  await audit(p,"practice");
  assert.equal(await p.locator(".cell").count(),64);
  assert.ok(await p.isHidden("#pool-panel"));
  const target = await p.locator(".cell:not(.open)").first().getAttribute("data-i");
  await p.click(".cell[data-i='"+target+"']");
  await p.waitForSelector(".cell.open[data-i='"+target+"']");
  if (!await p.isVisible("#result")){
    await p.click("#resign");
    await p.click("#confirm-submit");
  }
  await p.click("#back");
  await p.waitForSelector("#lobby");
  console.log("PASS practice");
}

async function accountSync(p, browser, secondBase) {
  const remote = await open(browser,secondBase,true);
  await language(p,"en");
  await customize(p,"violet","square");
  await remote.tap("#account");
  await verify(remote);
  await remote.waitForSelector("#auth",{state:"hidden"});
  await remote.waitForSelector('html[lang="en"]');
  assert.equal(await remote.textContent("#account-label"),"테스트고양이");
  await remote.waitForSelector('#cat-badge [data-hat="violet"][data-glasses="square"]');
  await remote.tap("#record");
  await remote.waitForSelector("#history li");
  await audit(remote,"English match history");
  await remote.keyboard.press("Escape");
  await language(remote,"auto","ko");
  await p.reload();
  await p.waitForSelector('#cat-badge [data-hat="violet"]');
  assert.equal(await p.getAttribute("html","lang"),"ko");
  await p.click("#account");
  await p.click("#link-google");
  await verify(p,"replacement");
  await p.waitForSelector("#manage-verified");
  await audit(p,"replace Google account");
  await p.fill("#current-password","a new password");
  await p.click("#manage-submit");
  await p.waitForSelector("#manage",{state:"hidden"});
  assert.equal((await remote.request.get(secondBase+"/api/profile")).status(),401);
  await remote.reload();
  await remote.tap("#account");
  await remote.tap("#forgot-password");
  assert.ok(await remote.isHidden("#manage-form"));
  await verify(remote,"replacement");
  await remote.waitForSelector("#manage-verified");
  await audit(remote,"recover with Google");
  await remote.fill("#new-password","reset-password");
  await remote.fill("#confirm-password","reset-password");
  await remote.tap("#manage-submit");
  await remote.waitForSelector("#manage",{state:"hidden"});
  assert.equal((await p.request.get(p.url()+"api/profile")).status(),401);
  await remote.context().close();
  await p.reload();
  await login(p,false,"reset-password");
  assert.ok(await p.isVisible('#cat-badge [data-hat="violet"]'));
  console.log("PASS Google login, cross-session preferences, rebinding, recovery and revocation");
}

async function accounts(p,browser,secondBase) {
  await p.click("#record");
  await p.waitForSelector("#profile");
  await audit(p,"match history");
  assert.equal(await p.locator("#history li").count(),2);
  assert.ok(await p.isHidden("#empty-history"));
  assert.deepEqual(await p.locator("#summary b").allTextContents(),["1","1","0","50%"]);
  await p.click("#change-password");
  await audit(p,"password change");
  await p.fill("#current-password","mms-temp-password");
  await p.fill("#new-password","a new password");
  await p.fill("#confirm-password","a new password");
  await p.click("#manage-submit");
  await p.waitForSelector("#manage",{state:"hidden"});
  await login(p,false,"a new password");
  await p.click("#account");
  await p.click("#logout");
  await p.waitForSelector("#profile",{state:"hidden"});
  await login(p,false,"a new password");
  await accountSync(p,browser,secondBase);
  await p.click("#account");
  await p.click("#delete-account");
  await audit(p,"account deletion");
  await p.fill("#current-password","reset-password");
  await p.click("#manage-submit");
  await p.waitForSelector("#confirm-submit");
  await audit(p,"deletion confirmation");
  await p.click("#confirm-submit");
  await p.waitForSelector("#manage",{state:"hidden"});
  assert.equal(await p.textContent("#account-label"),"로그인");
  assert.equal((await p.request.get(p.url()+"api/profile")).status(),401);
  console.log("PASS stats, password change, sign-out, sign-in, delete");
}

async function queue(p, mode, count, level="normal") {
  await p.click("#quick");
  await p.check("#rules input[value='"+mode+"']");
  await p.check("#party input[value='"+count+"']");
  await p.check("#levels input[value='"+level+"']");
  await p.click("#start");
  await p.waitForSelector("#ready");
  return p.textContent("#invite-code");
}

async function resign(p) {
  await p.click("#resign");
  await p.click("#confirm-submit");
}

async function joinAny(a,b,c) {
  await a.click("#create");
  await a.click("#start");
  await a.waitForSelector("#ready");
  assert.ok(await a.isHidden("#switch-any"));
  await c.click("#quick");
  await c.click("#join-any");
  await c.waitForSelector("#join-any-error");
  await c.keyboard.press("Escape");
  assert.equal(await a.locator("#seats .absent").count(),1,"joined a private room");
  await a.click("#leave");
  await a.waitForSelector("#lobby");

  const normal = await queue(a,"normal",3);
  await a.click("#ready");
  await a.waitForSelector("#seats .p1 .win");
  await a.click("#switch-any");
  await a.getByText("입장할 수 있는 대기방이 없어요.").waitFor();
  assert.ok(await a.isEnabled("#ready"));
  assert.equal(await a.textContent("#invite-code"),normal);
  assert.ok(await a.isVisible("#seats .p1 .win"), "failed transfer cleared ready");

  const hardcore = await queue(b,"hardcore",2,"easy");
  await c.click("#quick");
  await c.click("#join-any");
  await c.waitForSelector("#seats .p2 .me");
  assert.equal(await c.textContent("#invite-code"),hardcore);
  assert.ok(await c.isHidden("#switch-any"));
  await c.click("#leave");
  await c.waitForSelector("#lobby");
  await b.waitForSelector("#switch-any");
  await b.click("#switch-any");
  await b.waitForSelector("#seats .p2 .me");
  assert.equal(await b.textContent("#invite-code"),normal);
  await a.waitForSelector("#seats .p2:not(.absent)");
  await c.click("#quick");
  await c.click("#join-any");
  await c.waitForSelector("#seats .p3 .me");
  assert.equal(await c.textContent("#invite-code"),normal);
  await Promise.all([a,b,c].map(p=>p.click("#leave")));
  await Promise.all([a,b,c].map(p=>p.waitForSelector("#lobby")));
  console.log("PASS public quick join, no private joins, room priority, switching and failed search");
}

async function multi(browser,a,b,base,secondBase) {
  const c=await open(browser,base,false);
  const d=await open(browser,secondBase,true);
  await c.setViewportSize({width:320,height:740});
  await joinAny(a,b,c);
  const normal=await queue(a,"normal",3);
  const hardcore=await queue(b,"hardcore",3);
  const four=await queue(c,"normal",4);
  assert.equal(new Set([normal,hardcore,four]).size,3);
  assert.equal(await queue(d,"normal",3),normal);
  await a.waitForSelector("#seats .p2:not(.absent)");
  assert.equal(await b.locator("#seats .absent").count(),2);
  assert.equal(await c.locator("#seats .absent").count(),3);
  await fits(c);
  await audit(c,"four-player waiting room");
  await b.click("#leave");
  await c.click("#leave");
  await a.click("#ready");
  await d.click("#ready");
  assert.equal(await queue(b,"normal",3),normal);
  await b.waitForSelector("#seats .p2 .win");
  assert.ok(await a.isVisible("#waiting"));
  await b.click("#ready");
  for (const p of [a,b,d]) {
    await p.waitForSelector("#players .p3");
    assert.equal(await p.locator("#players .score").count(),3);
    assert.ok(await p.isHidden("#idle"));
    await fits(p);
  }
  await audit(b,"mobile three-player game");
  await resign(a);
  await a.waitForSelector("#spectator");
  await audit(a,"spectator");
  assert.ok(await a.isHidden("#tools"));
  assert.ok(await b.isVisible("#tools"));
  await resign(d);
  await b.waitForSelector("#result-title.win");
  for (const p of [a,d]) await p.waitForSelector("#result-title.loss");
  await Promise.all([a,b,d].map(p=>p.click("#back")));
  console.log("PASS independent mode and seat queues, 3-player game and spectator");

  const group=[a,b,c,d];
  const code=await queue(a,"hardcore",4,"mega");
  for (const p of [b,c,d]) assert.equal(await queue(p,"hardcore",4,"mega"),code);
  await Promise.all(group.map(p=>p.click("#ready")));
  for (const p of group) {
    await p.waitForSelector("#players .p4");
    await p.waitForSelector(".cell.zero.start[data-i='5050']");
    assert.ok(await p.isVisible("#idle"));
    assert.ok(await p.isVisible("#map-panel"));
    assert.ok(await p.locator(".cell").count() < 1500,"mounted the entire 10,000-cell board");
    await fits(p);
  }
  await audit(c,"small four-player mega game");
  await audit(a,"desktop four-player mega game");
  const before=await a.locator("#viewport").evaluate(el=>[el.scrollLeft,el.scrollTop]);
  const box=await a.locator("#viewport").boundingBox();
  const x=box.x+box.width/2+95, y=box.y+box.height/2;
  await a.mouse.move(x,y);
  await a.mouse.down();
  await a.mouse.move(x-96,y-64,{steps:8});
  await a.mouse.up();
  const after=await a.locator("#viewport").evaluate(el=>[el.scrollLeft,el.scrollTop]);
  assert.ok(after[0]-before[0]>85 && after[1]-before[1]>55,"dragging the grid must scroll both axes");
  await a.click("#recenter");
  await a.waitForSelector(".cell.zero.start[data-i='5050']");
  assert.equal(await a.locator(".cell.open.p1").count(),0,"panning opened a tile");
  await a.click("#map",{position:{x:5,y:5}});
  await a.waitForSelector(".cell[data-i='0']");
  const cell = a.locator(".cell:not(.open)").first();
  const i=await cell.getAttribute("data-i");
  await cell.click({button:"right"});
  await a.waitForSelector(".cell.flag");
  await a.click("#recenter");
  await a.waitForSelector(".cell[data-i='"+i+"']",{state:"detached"});
  await a.click("#map",{position:{x:5,y:5}});
  await a.waitForSelector(".cell.flag[data-i='"+i+"']");
  await b.click("#map",{position:{x:5,y:5}});
  await b.waitForSelector(".cell[data-i='"+i+"']");
  assert.equal(await b.locator(".cell.flag").count(),0);
  await a.reload();
  await a.waitForSelector("#map-panel");
  await a.click("#map",{position:{x:5,y:5}});
  await a.waitForSelector(".cell.flag[data-i='"+i+"']");
  await a.click(".cell.flag",{button:"right"});
  await a.waitForSelector(".cell.question");
  await a.click(".cell.question",{button:"right"});
  await a.waitForSelector(".cell.question",{state:"detached"});
  await a.focus(".cell[data-i='0']");
  await a.keyboard.press("Control+End");
  await a.waitForSelector(".cell[data-i='9999']:focus");
  await a.click("#recenter");
  await b.tap("#zoom");
  await b.tap("#recenter");
  await b.waitForSelector(".cell.zero.start[data-i='5050']");
  for (const p of [a,b,c]) await resign(p);
  await d.waitForSelector("#result-title.win");
  await audit(d,"four-player result");
  await Promise.all(group.map(p=>p.click("#rematch")));
  for(const p of group) await p.waitForSelector("#tools");
  await Promise.all(group.map(p=>p.click("#leave")));
  await Promise.all(group.map(p=>p.click("#confirm-submit")));
  for(const p of group) await p.waitForSelector("#lobby");
  console.log("PASS 4-player 100×100, map, keyboard, private updates, resume and rematch");
}

async function withoutGoogle(browser) {
  const base = await startServer(undefined,false);
  const p = await open(browser,base,false,"fr-FR");
  assert.equal(await p.getAttribute("html","lang"),"en","unsupported locale should use English");
  await p.click("#account");
  await p.waitForSelector("#auth-unavailable");
  await audit(p,"login without Google client");
  assert.ok(await p.isVisible("#password"));
  assert.ok(await p.isHidden("#switch-auth"));
  assert.ok(await p.isHidden("#forgot-password"));
  assert.equal(await p.locator("iframe").count(),0);
  const signup = await p.request.post(base+"/api/auth/signup",{
    headers:{Origin:base},data:{name:"WithoutGoogle",password:"guest-password"}
  });
  assert.equal(signup.status(),403);
  assert.equal((await signup.json()).code,"google_disabled");
  await p.keyboard.press("Escape");
  await p.click("#practice");
  await p.click("#start");
  await p.waitForSelector(".cell.zero.start");
  assert.match(await p.textContent("#players"),/Explorer[A-F0-9]{4}/);
  await p.click("#leave");
  await p.click("#confirm-submit");
  await p.waitForSelector("#lobby");
  await p.context().close();
  console.log("PASS disabled signup without Google, browser language fallback and guest play");
}

async function main() {
  let browser;
  try{
    execFileSync("go",["test","-c","-o",bin,"./cmd/server"],{stdio:"inherit"});
    const base = await startServer();
    const secondBase = emulator ? await startServer() : base;
    browser = await chromium.launch();
    const a = await open(browser,base,false);
    const b = await open(browser,secondBase,true);
    assert.equal(await a.getAttribute("footer a","href"),"https://github.com/elecbug/mms");
    await audit(a,"lobby");
    await audit(b,"mobile lobby");
    for(const id of ["nickname","help","privacy"]){
      await a.click("#"+id);
      await a.waitForSelector("dialog[open]");
      await audit(a,id);
      await a.keyboard.press("Escape");
    }
    for(const width of [320,375,390,540,735,736,768,810,895,900,1024,1366]){
      await a.setViewportSize({width,height:768});
      await fits(a);
    }
    await preferences(browser,base,a,b);
    await login(a,true,"mms-temp-password");
    for (const width of [320,360,390,530,531,540,700,736,930,1001,1366]) {
      await a.setViewportSize({width,height:768});
      await fits(a);
      assert.ok(await a.evaluate(()=>{
        const rect = id => document.getElementById(id).getBoundingClientRect();
        return rect("record").left >= rect("home").right && rect("account").right <= innerWidth-7;
      }),"account controls do not fit at "+width);
    }
    await a.click("#record");
    await a.waitForSelector("#empty-history");
    await audit(a,"empty match history");
    assert.ok(await a.isHidden("#history"));
    await a.keyboard.press("Escape");
    await play(a,b,secondBase);
    await practice(b);
    await accounts(a,browser,secondBase);
    await multi(browser,a,b,base,secondBase);
    await a.click("#quick");
    await audit(a,"quick game settings");
    await a.check('#party [value="2"]');
    await a.click("#start");
    await a.waitForSelector("#ready");
    await b.click("#quick");
    await b.check('#party [value="2"]');
    await b.click("#start");
    await a.waitForSelector(".rival.p2:not(.absent)");
    await b.waitForSelector(".rival.p1:not(.absent)");
    await a.click("#leave");
    await b.click("#leave");
    await Promise.all([a.waitForSelector("#lobby"),b.waitForSelector("#lobby")]);
    await withoutGoogle(browser);
    assert.deepEqual(errors,[]);
    console.log("PASS quick matchmaking, lobby widths, no page errors");
    if (accessibility) console.log("PASS accessibility on",audited.size,"views");
  } finally {
    if(browser) await browser.close();
    for (const child of servers){
      if(child.exitCode===null && child.signalCode===null){
        const exited = once(child, "exit");
        child.kill("SIGTERM");
        await exited;
      }
    }
    rmSync(tmp,{recursive:true,force:true});
  }
}
main().catch(e=>{console.error(e,errors);process.exitCode=1});

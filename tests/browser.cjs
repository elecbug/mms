// Browser smoke test using disposable local servers. With a Firestore emulator,
// each player uses a separate process connected to an isolated demo project.
const assert = require("node:assert/strict");
const {execFileSync, spawn} = require("node:child_process");
const {randomBytes} = require("node:crypto");
const {once} = require("node:events");
const {mkdtempSync, readFileSync, rmSync} = require("node:fs");
const {createServer} = require("node:net");
const {tmpdir} = require("node:os");
const {join} = require("node:path");
const {setTimeout: delay} = require("node:timers/promises");
const {chromium} = require("playwright");

const tmp = mkdtempSync(join(tmpdir(), "mms-browser-"));
const bin = join(tmp, "mms");
const servers = new Map();
const project = "demo-mms-" + randomBytes(6).toString("hex");
const emulator = process.env.FIRESTORE_EMULATOR_HOST;
const errors = [];
const interruptedChecks = new Map();
const accessibility = process.env.MMS_A11Y === "1";
const audited = new Set();

const seeded = new Set();
async function startServer(previousBase, google = true, adminID = "", database = google ? "test" : "guest", signupMode = "open") {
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
      MMS_BROWSER_LEGACY:google && !seeded.has(database) ? "1" : "",
      MMS_ADMIN_ID:adminID,
      MMS_BROWSER_FIXTURE:"1", MMS_DB_PATH:join(tmp,database+".db"),
      MMS_GOOGLE_CLIENT_ID:google ? "123-test.apps.googleusercontent.com" : "",
      MMS_SIGNUP_MODE:signupMode, MMS_INVITE_CODE:signupMode==="invite" ? "MMS12345" : "",
      ADDR:addr, MMS_DB_BACKEND:emulator ? "firestore" : "file", GOOGLE_CLOUD_PROJECT:project+"-"+database,
      FIRESTORE_EMULATOR_HOST:emulator || "", IDLE_AFTER:"60"
    },
    stdio:"inherit"
  });
  const base = "http://" + addr;
  seeded.add(database);
  servers.set(base,child);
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
  const child = servers.get(base);
  const exited = once(child, "exit");
  const offline = a.waitForSelector("#connection:not(.online)");
  for (const page of [a,b]) {
    if (new URL(page.url()).origin===base) interruptedChecks.set(page,base+"/api/notifications");
  }
  const reconnected = Promise.all([...interruptedChecks].map(([p,url])=>
    p.waitForResponse(r=>r.url()===url && r.ok())));
  child.kill("SIGKILL");
  await Promise.all([offline, exited]);
  await startServer(base);
  await reconnected;
  interruptedChecks.clear();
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
      // GIS uses both injected CSS and inline styles. Exercise the frame CSP.
      const style = document.createElement("style");
      style.textContent = "#fixture-google { height: 40px; color: #222; background: white }";
      document.head.append(style);
      button.setAttribute("style", "width:" + opts.width + "px");
      button.dataset.action = opts.text;
      const labels = {
        signin_with:["Google로 로그인","Sign in with Google"],
        signup_with:["Google로 가입","Sign up with Google"],
        continue_with:["Google로 계속하기","Continue with Google"]
      };
      button.textContent = labels[opts.text][opts.locale === "ko" ? 0 : 1];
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

async function preparePage(browser, base, mobile, locale = "ko-KR", timezoneId) {
  const context = await browser.newContext({locale, timezoneId, ...(mobile
    ? {isMobile:true, hasTouch:true, viewport:{width:390,height:844}}
    : {viewport:{width:1366,height:768}})});
  const p = await context.newPage();
  await p.route("https://accounts.google.com/gsi/client**", route => route.fulfill({
    contentType:"text/javascript", body:"("+fakeGoogle.toString()+")()"
  }));
  p.setDefaultTimeout(8000);
  if (accessibility) await p.addInitScript({path:require.resolve("axe-core/axe.min.js")});
  p.on("pageerror", e => errors.push(e.message));
  p.on("console", e => {
    if (e.type()!=="error" || e.text().includes("401")) return;
    // Recipient, first login ID and signup policy tests exercise these errors.
    if (e.location().url===base+"/api/auth/recipient" && e.text().includes("404")) return;
    if (e.location().url===base+"/api/auth/setup" && e.text().includes("409")) return;
    if (e.location().url===base+"/api/auth/google-verify" && e.text().includes("409")) return;
    // A notification check can overlap replacement of the local server.
    if (interruptedChecks.get(p)===e.location().url &&
        /net::ERR_(CONNECTION_(REFUSED|RESET|CLOSED)|EMPTY_RESPONSE|INCOMPLETE_CHUNKED_ENCODING)/.test(e.text())) return;
    const url = e.location().url;
    const endpoint = url.startsWith(base+"/api/") ? new URL(url).pathname+" " : "";
    errors.push(endpoint+e.text());
  });
  return p;
}

async function open(browser, base, mobile, locale, timezoneId) {
  const p = await preparePage(browser,base,mobile,locale,timezoneId);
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

async function lobbyFits(p) {
  await p.waitForSelector(".top nav #customize #cat-badge canvas");
  await fits(p);
  const labels = await p.getAttribute("html","lang") === "en" ?
    ["Public match","Private match","Solo practice"] : ["공개 대전","비공개 대전","혼자 연습"];
  const choices = p.locator("#lobby :is(#quick,#private,#practice,#create,#join):visible");
  assert.deepEqual(await choices.evaluateAll(nodes=>nodes.map(button=>button.id)),["quick","private","practice"]);
  assert.ok((await choices.allTextContents()).every((text,i)=>text.includes(labels[i])));
  assert.ok(await choices.evaluateAll(nodes=>nodes.every(el=>el.scrollWidth <= el.clientWidth+1)));
  assert.ok(await p.locator("footer #help").evaluate(button=>{
    const help = button.getBoundingClientRect(), footer = button.parentElement.getBoundingClientRect();
    return help.width >= 44 && help.height >= 44 && Math.abs(help.right-footer.right) < 1 &&
      help.left >= document.getElementById("privacy").getBoundingClientRect().right;
  }),"lobby help overlaps the footer or is too small");
  assert.ok(await p.locator(".top nav button:visible").evaluateAll(buttons=>{
    let edge = document.getElementById("home").getBoundingClientRect().right;
    for (const button of buttons) {
      const box = button.getBoundingClientRect();
      if (box.left < edge || box.width < 36 || box.height < 36) return false;
      edge = box.right;
    }
    return buttons.at(-1).id === "account" && edge <= innerWidth-7;
  }),"lobby menu touch targets overlap or do not fit at "+p.viewportSize().width);
}

async function matchChoices(p, isPublic) {
  const dialog = p.locator("#match-dialog[open]");
  await dialog.waitFor();
  const actions = dialog.locator(".match-choice:visible");
  assert.deepEqual(await actions.evaluateAll(nodes=>nodes.map(button=>button.id)),isPublic ? ["join-any","find"] : ["create","join"]);
  assert.equal(await p.locator("#settings:visible,#join-dialog:visible").count(),0);
  assert.ok(await dialog.evaluate(el=>el.scrollWidth <= el.clientWidth+1));
  await fits(p);
}

async function lobbyLabels(p) {
  await p.focus("#home");
  await p.mouse.move(0,0);
  assert.equal(await p.locator(".top nav .nav-label:visible").count(),0);
  for (const button of await p.locator(".top nav button:visible").all()) {
    await button.hover();
    const label = button.locator(".nav-label");
    await label.waitFor();
    const box = await label.boundingBox();
    assert.ok((await label.innerText()).trim() && box.x >= 0 && box.x+box.width <= p.viewportSize().width);
  }
  await p.mouse.move(0,0);
  await p.keyboard.press("Tab");
  await p.waitForSelector(".top nav button:focus-visible .nav-label");
}

async function authView(p, signup) {
  const control = p.frameLocator("#google iframe").locator("#fixture-google");
  await control.waitFor();
  assert.equal(await control.getAttribute("data-action"),signup ? "signup_with" : "signin_with");
  assert.equal(await control.evaluate(node => node.offsetHeight),40);
  assert.ok(await control.evaluate(node => node.offsetWidth === node.parentElement.clientWidth));
  assert.ok(await p.isHidden("#google [role=status]"));
  for (const id of ["name","password","auth-submit","forgot-password"]) {
    assert.equal(await p.isVisible("#"+id),!signup,id+" visibility");
  }
  assert.ok(await p.isHidden("#link-google") && await p.isHidden("#invite-input"));
  const english = await p.getAttribute("html","lang") === "en";
  const signIn = english ? "Sign in" : "로그인", create = english ? "Create account" : "회원가입";
  assert.equal(await p.textContent("#auth-title"),signup ? create : signIn);
  assert.equal((await p.textContent("#switch-auth")).trim(),signup ? (english ? "Back to sign in" : "로그인으로 돌아가기") : create);
  assert.ok(await p.locator("#auth").evaluate(el => el.scrollWidth <= el.clientWidth+1));
  if (!signup) assert.ok(await p.locator("#switch-auth").evaluate(el =>
    el.getBoundingClientRect().top >= document.getElementById("auth-submit").getBoundingClientRect().bottom));
  await fits(p);
  await audit(p,(english ? "English mobile " : "")+(signup ? "Google signup" : "login"));
}

async function googleSignup(p, password) {
  await authView(p,false);
  const base = new URL(p.url()).origin;
  const session = async () => (await (await p.request.get(base+"/api/auth/session")).json()).user;
  const profile = async () => (await p.request.get(base+"/api/profile")).json();
  // A new Google identity must not silently register through the sign-in button.
  const prior = await session();
  const [unknown] = await Promise.all([p.waitForResponse("**/api/auth/google-verify"),verify(p)]);
  assert.equal(unknown.status(),409);
  assert.equal((await unknown.json()).code,"google_unknown");
  await p.waitForSelector("#google [role=alert]");
  assert.deepEqual(await session(),prior);
  await p.click("#switch-auth");
  await authView(p,true);
  const [registered] = await Promise.all([p.waitForResponse("**/api/auth/signup"),verify(p)]);
  assert.equal(registered.status(),200);
  const payload = registered.request().postDataJSON();
  assert.ok(payload.proof && !("name" in payload) && !("password" in payload));
  await p.waitForSelector("#auth",{state:"hidden"});
  const user = await session(), before = await profile();
  assert.ok(user.google && !user.guest && !user.hasPassword);
  assert.match(user.name,/^[가-힣a-zA-Z0-9_-]{2,16}$/);
  assert.equal(await p.textContent("#account-label"),user.name);
  assert.ok(before.accountId);
  assert.equal(before.coins,10);
  await p.click("#account");
  await p.waitForSelector("#setup-login");
  assert.ok(await p.isHidden("#change-password") && await p.isHidden("#reset-password"));
  await audit(p,"Google-only account");
  await p.click("#logout");
  await p.waitForSelector("#profile",{state:"hidden"});

  // A duplicate signup stays signed out until the member chooses sign in.
  await p.click("#account");
  await p.click("#switch-auth");
  const [duplicate] = await Promise.all([p.waitForResponse("**/api/auth/google-verify"),verify(p)]);
  assert.equal(duplicate.status(),409);
  assert.equal((await duplicate.json()).code,"google_taken");
  await p.waitForSelector("#google [role=alert]");
  assert.equal((await p.request.get(base+"/api/profile")).status(),401);
  await p.click("#switch-auth");
  await authView(p,false);
  const [signedIn] = await Promise.all([p.waitForResponse("**/api/auth/google"),verify(p)]);
  assert.equal(signedIn.status(),200);
  await p.waitForSelector("#auth",{state:"hidden"});
  assert.deepEqual(await session(),user);
  assert.equal((await profile()).accountId,before.accountId);
  await p.click("#account");
  await p.click("#setup-login");
  assert.ok(await p.isHidden("#manage-form"));
  await verify(p);
  await p.waitForSelector("#setup-name");
  assert.equal(await p.inputValue("#setup-name"),user.name);
  await audit(p,"first login ID and password");
  await p.fill("#setup-name","legacycat");
  await p.fill("#new-password",password);
  await p.fill("#confirm-password",password);
  const [conflict] = await Promise.all([p.waitForResponse("**/api/auth/setup"),p.click("#manage-submit")]);
  assert.equal(conflict.status(),409);
  assert.equal((await conflict.json()).code,"taken");
  await p.waitForSelector("#manage-error");
  assert.deepEqual(await session(),user,"an existing ID must not change the account");
  await p.fill("#setup-name","테스트고양이");
  await p.click("#manage-submit");
  await p.waitForSelector("#profile-actions");
  assert.ok(await p.isHidden("#setup-login") && await p.isVisible("#change-password"));
  assert.deepEqual(await session(),{...user,name:"테스트고양이",hasPassword:true});
  assert.deepEqual(await profile(),before,"setting up password login changed player data");
  await p.keyboard.press("Escape");
  console.log("PASS separate Google sign-in and signup, optional login ID, name conflict and retained profile");
}

async function login(p, signup, password) {
  await p.click("#account");
  if (signup) {
    await googleSignup(p,password);
  } else {
    await p.fill("#name","테스트고양이");
    await p.fill("#password",password);
    await p.click("#auth-submit");
    await p.waitForSelector("#auth",{state:"hidden"});
  }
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

// A modal can scroll horizontally without increasing the document width.
async function catDialogFits(p,id) {
  await fits(p);
  const dialog = p.locator(id+"[open]");
  await dialog.waitFor();
  const overflow = await dialog.evaluate(root => {
    const panels = root.querySelectorAll("#cat-menu, #cat-options, fieldset, .reward-progress, .reward-progress li, #shop-filters, #shop-items, #shop-rewards");
    return [root,...panels].filter(el=>el.scrollWidth>el.clientWidth+1).map(el=>el.id || el.className);
  });
  assert.deepEqual(overflow,[],id+" scrolls horizontally at "+p.viewportSize().width);
}

async function openPerks(page) {
  await page.click("#customize");
  await page.click("#cat-menu [data-tab=perks]");
  await page.waitForSelector("#cat-options #streak-list li");
}

async function customize(p, hat, glasses) {
  await p.click("#customize");
  await p.waitForSelector("#cat-preview canvas");
  await catDialogFits(p,"#customizer");
  await audit(p,"cat outfits");
  await p.click('#cat-menu [data-tab=head]');
  await p.check('#hats input[value="'+hat+'"]');
  await p.click('#cat-menu [data-tab=face]');
  await p.check('#glasses input[value="'+glasses+'"]');
  const appearance = '.avatar[data-hat="'+hat+'"][data-glasses="'+glasses+'"]';
  await p.waitForSelector("#cat-preview " + appearance);
  assert.ok(await p.locator("#cat-preview canvas").evaluate(el => {
    const pixels = el.getContext("2d").getImageData(0,0,el.width,el.height).data;
    return new Set(new Uint32Array(pixels.buffer)).size > 7;
  }), "empty cat sprite");
  await audit(p,"customize cat");
  await p.click("#cat-save");
  await p.waitForSelector("#customizer",{state:"hidden"});
  await p.waitForSelector("#cat-badge " + appearance);
}

const specialPerks = {
  dollar:"glasses", detector:"hand", laser:"glasses", comeback:"head", ghost:"fur",
  superghost:"fur", scope:"glasses", cosmos:"effect", hourglass:"hand", battlefield:"effect"
};

async function wardrobe(page) {
  const tab = name => page.click("#cat-menu [data-tab="+name+"]");
  const choose = (name,value) => page.check('#cat-options [name="'+name+'"][value="'+value+'"]');
  async function lockedPart(part,value,condition) {
    const item = page.locator("#"+part+" button[data-value="+value+"]");
    const before = await page.getAttribute("#cat-preview canvas","data-"+part);
    assert.ok(await item.isDisabled());
    await item.hover();
    assert.ok(await item.evaluate(button => {
      const art = button.querySelector("canvas").getBoundingClientRect();
      const lock = button.querySelector(".item-lock").getBoundingClientRect();
      return lock.width > 0 && lock.height > 0 &&
        Math.abs(lock.x + lock.width/2 - art.x - art.width/2) < 2 &&
        Math.abs(lock.y + lock.height/2 - art.y - art.height/2) < 2;
    }), "center the lock on "+value);
    await page.waitForSelector("#cat-hint");
    assert.match(await page.textContent("#cat-hint"),condition);
    // aria-disabled controls still receive events so players can inspect them.
    await item.dispatchEvent("click");
    assert.equal(await page.getAttribute("#cat-preview canvas","data-"+part),before);
  }
  const outfit = '[data-fur="tortie"][data-head="beanie"][data-frame="gold"][data-lens="mint"][data-left="pick"][data-right="fish"]';
  await page.evaluate(() => localStorage.setItem("mms:avatar",JSON.stringify({
    fur:"tabby", neck:"medal", glasses:"comet", effect:"fireworks", head:"laurel", left:"phoenix",
    hat:"sunset", frame:"nebula", lens:"berry", accent:"matcha", mark:"paw", mood:"smug"
  })));
  await page.click("#customize");
  await page.waitForSelector('#cat-preview [data-fur="tabby"][data-neck=""][data-glasses=""][data-effect=""][data-head=""][data-left=""]');
  await page.waitForSelector('#cat-preview [data-hat=""][data-frame=""][data-lens=""][data-accent=""][data-mark=""][data-mood=""]');
  assert.ok(await page.isHidden("#cat-coins"));
  await tab("coat");
  await choose("mark","heart");
  await page.click("#cat-shop");
  await catDialogFits(page,"#shop");
  assert.ok(await page.isDisabled("#shop-buy"));
  assert.ok(await page.isHidden("#shop-wallet"));
  await page.click('#shop-items [data-item="head:orbit"]');
  await page.waitForSelector('#shop-preview [data-fur="tabby"][data-mark="heart"][data-head="orbit"]');
  assert.equal(await page.getAttribute('#shop-items [aria-pressed="true"]',"data-item"),"head:orbit");
  await audit(page,"guest shop preview");
  await page.keyboard.press("Escape");
  await page.waitForSelector("#cat-shop:focus");
  assert.ok(await page.isChecked('#mark [value="heart"]'));
  await page.waitForSelector('#cat-preview [data-mark="heart"][data-head=""]');
  await page.click("#cat-undo");
  await page.waitForSelector('#cat-preview [data-mark=""][data-fur="tabby"]');
  await page.click("#cat-redo");
  await page.waitForSelector('#cat-preview [data-mark="heart"]');
  assert.equal(await page.locator("#cat-menu :is([data-tab=wins],[data-tab=decorations])").count(),0);
  await tab("perks");
  assert.equal(await page.locator('.reward-progress li[data-status="locked"] .item-lock').count(),18);
  for (const id of Object.keys(specialPerks)) {
    const perk = page.locator("#cat-"+id);
    assert.equal(await perk.locator("small").textContent(),"???");
    assert.equal(await perk.getAttribute("aria-description"),"???");
    await perk.focus();
    assert.equal(await page.textContent("#cat-hint"),"???");
  }
  await page.focus("#cat-wins100");
  await page.waitForSelector("#cat-hint");
  assert.match(await page.textContent("#cat-hint"),/100승/);
  await audit(page,"guest perks");
  await tab("looks");
  assert.ok(await page.isHidden("#cat-hint"));
  await page.click("#cat-stage");
  assert.ok(await page.isVisible("#cat-speech"));
  await page.click('.outfits button:nth-of-type(2)');
  await tab("extras");
  assert.equal(await page.locator("#cat-menu [data-tab=extras] + [data-tab=effects] + [data-tab=hands]").count(),1);
  assert.equal(await page.textContent("#cat-menu [data-tab=effects]"),"주변 효과");
  assert.equal(await page.locator("#cat-options #effect").count(),0);
  assert.ok(await page.locator("#cat-options").getByText("등",{exact:true}).isVisible());
  assert.equal(await page.locator('.decoration-card[aria-disabled="true"] .item-lock').count(),5);
  assert.equal(await page.locator(".decoration-card[data-decoration=cosmos]").count(),0);
  await audit(page,"locked back accessories");
  await tab("coat");
  await lockedPart("fur","ghost",/^\?\?\?$/);
  await lockedPart("fur","superghost",/^\?\?\?$/);
  for (const fur of ["","tabby","ginger","siamese","calico","tortie"]) {
    await choose("fur",fur);
    await page.waitForSelector('#cat-preview [data-fur="'+fur+'"]');
  }
  await choose("mark","whiskers");
  await audit(page,"fur and markings");
  await tab("face");
  await choose("mood","");
  await choose("glasses","");
  const eyes = new Set();
  for (const lens of ["","gold","mint"]) {
    await choose("lens",lens);
    eyes.add(await page.locator("#cat-preview canvas").evaluate(canvas=>canvas.toDataURL()));
  }
  assert.equal(eyes.size,3,"lens color should visibly change the eyes without glasses");
  await choose("mood","wink");
  await choose("glasses","square");
  await choose("frame","gold");
  await lockedPart("glasses","comet",/200승/);
  await lockedPart("glasses","dollar",/^\?\?\?$/);
  await lockedPart("glasses","laser",/^\?\?\?$/);
  await lockedPart("glasses","scope",/^\?\?\?$/);
  await tab("head");
  await choose("head","beanie");
  await choose("hat","mint");
  await lockedPart("head","trophy",/10연승/);
  await lockedPart("head","laurel",/1,000승/);
  await lockedPart("head","comeback",/^\?\?\?$/);
  await audit(page,"guest hats");
  await tab("extras");
  await choose("neck","scarf");
  await choose("accent","coral");
  await lockedPart("neck","medal",/100승/);
  await audit(page,"cat accessories");
  await tab("effects");
  assert.equal(await page.locator("#cat-options :is(#neck,#accent,#decoration)").count(),0);
  await choose("effect","snow");
  await page.waitForSelector('#cat-preview [data-neck="scarf"][data-accent="coral"][data-effect="snow"]');
  await lockedPart("effect","fireworks",/500승/);
  await lockedPart("effect","cosmos",/^\?\?\?$/);
  await lockedPart("effect","battlefield",/^\?\?\?$/);
  await audit(page,"cat effects");
  await tab("hands");
  await lockedPart("left","detector",/^\?\?\?$/);
  await lockedPart("left","hourglass",/^\?\?\?$/);
  await choose("left","fish");
  await page.click("#right-hand");
  await lockedPart("right","detector",/^\?\?\?$/);
  await lockedPart("right","hourglass",/^\?\?\?$/);
  await choose("right","pick");
  await page.click(".which-hand .swap");
  await page.waitForSelector("#cat-preview "+outfit);
  await audit(page,"held items");
  await tab("looks");
  await page.click(".slot:first-of-type .look-card");
  await page.click("#cat-random");
  await page.click("#cat-undo");
  await page.waitForSelector("#cat-preview "+outfit);
  await page.click("#cat-redo");
  await page.click("#cat-reset");
  await page.click(".slot:first-of-type .look-card");
  await page.waitForSelector("#cat-preview "+outfit);
  await audit(page,"saved outfit");
  const [sticker] = await Promise.all([page.waitForEvent("download"),page.click("#cat-png")]);
  assert.equal(sticker.suggestedFilename(),"mms-cat.png");
  const png = readFileSync(await sticker.path());
  assert.equal(png.toString("ascii",1,4),"PNG");
  assert.equal(png.readUInt32BE(16),960);
  assert.equal(png.readUInt32BE(20),960);
  await page.click("#cat-save");
  await page.waitForSelector("#cat-badge "+outfit);
  await page.reload();
  await page.waitForSelector("#cat-badge "+outfit);
  console.log("PASS layers, both paws, undo, saved outfits and sticker export");
}

async function checkCatIdle(page, selector, expected) {
  // Read the live canvases in one frame. Fast AI turns replace the cards,
  // and a mine reaction temporarily takes the place of the idle animation.
  await page.waitForFunction(({selector,expected})=>{
    const cats = [...document.querySelectorAll(selector)];
    return cats.length && cats.every(cat=>cat.getAnimations({subtree:true})
      .some(animation=>animation.animationName === "cat-idle") === expected);
  },{selector,expected});
}

async function outfitLayers(page) {
  await page.evaluate(async () => {
    const modules = performance.getEntriesByType("resource");
    const {avatar,liveAvatar} = await import(modules.find(r=>r.name.endsWith("/avatar.js")).name);
    const {parts} = await import(modules.find(r=>r.name.endsWith("/cat-catalog.js")).name);
    const pixels = choice => {
      const cat = avatar({head:"bare",...choice});
      const image = cat.getContext("2d").getImageData(0,0,cat.width,cat.height);
      return new Uint32Array(image.data.buffer);
    };
    const base = pixels({});
    // Compare actual frame-zero pixels. An opaque foreground may cover a
    // background detail but must never change the rest of that layer.
    function checkLayers(back,front) {
      const bg = pixels(back), fg = pixels(front), combined = pixels({...back,...front});
      const bad = combined.findIndex((p,i) => p !== (fg[i] === base[i] ? bg[i] : fg[i]));
      if (bad >= 0) throw Error("Unexpected pixel "+bad+" for "+JSON.stringify({back,front}));
    }
    const ghost = pixels({fur:"superghost"});
    for (const decoration of Object.keys(parts.decoration).filter(Boolean)) {
      for (const effect of Object.keys(parts.effect)) checkLayers({effect},{decoration});
      for (const head of Object.keys(parts.head)) checkLayers({decoration},{head});
      // The spirits have opaque eyes and translucent trails over the wings.
      const dressed = pixels({fur:"superghost",decoration});
      if (ghost.some((p,i) => !base[i] && (p >>> 24) === 255 && p !== dressed[i])) {
        throw Error("Missing spirit detail with "+decoration);
      }
    }
    if (!liveAvatar({decoration:"early",effect:"snow"}).dataset.motion) {
      throw Error("A static effect stopped the wing animation");
    }
    for (const prop of Object.keys(parts.left).filter(Boolean)) {
      const hands = {left:prop,right:prop}, held = pixels(hands);
      for (const neck of Object.keys(parts.neck).filter(Boolean)) {
        const empty = pixels({neck}), full = pixels({...hands,neck});
        if (full.some((p,i) => p !== empty[i] && (p !== held[i] || empty[i] !== base[i]))) {
          throw Error("Paw pose changed neckwear "+JSON.stringify({prop,neck}));
        }
      }
    }
    // Sample the cheek and catchlight from the unmodified 40px sprite.
    const fur = base[14*40+16], highlight = base[17*40+14];
    for (const mood of ["","wink","shock"]) {
      const natural = pixels({mood});
      for (const lens of Object.keys(parts.lens)) {
        if (pixels({mood,lens}).some((p,i) => p !== natural[i] && (natural[i] === fur || natural[i] === highlight))) {
          throw Error("Lens changed the eye shape "+JSON.stringify({mood,lens}));
        }
      }
    }
  });
  console.log("PASS independent hat, back, effect, spirit, neckwear and lens artwork");
}

async function accessoryMotion(page) {
  await page.clock.install();
  await page.reload();
  await page.waitForSelector('#cat-badge canvas[data-head=""]');
  await checkCatIdle(page,"#cat-badge canvas",true);
  await page.click("#customize");
  await page.click("[data-tab=head]");
  await checkCatIdle(page,"#cat-preview",true);
  await checkCatIdle(page,"#cat-options canvas",false);
  await page.check('#head [value="sprout"]');
  const preview = page.locator('#cat-preview canvas[data-head="sprout"]');
  const frame = () => preview.evaluate(canvas => canvas.toDataURL());
  const changes = image => page.waitForFunction(before => document.querySelector("#cat-preview canvas").toDataURL() !== before, image);
  await changes(await frame());
  await page.emulateMedia({reducedMotion:"reduce"});
  await page.clock.runFor(300);
  await checkCatIdle(page,"#cat-preview",false);
  const still = await frame();
  for (let i=0;i<8;i++) {
    await page.clock.runFor(250);
    assert.equal(await frame(),still,"accessory moved with reduced motion enabled");
  }
  await page.emulateMedia({reducedMotion:"no-preference"});
  await changes(still);
  await checkCatIdle(page,"#cat-preview",true);
  console.log("PASS idle cats, static thumbnails, accessory animation and live reduced motion preference");
}

async function preferences(browser, base, a, b) {
  const english = await open(browser,base,true,"en-GB");
  await english.setViewportSize({width:320,height:650});
  assert.equal(await english.getAttribute("html","lang"),"en");
  await english.waitForSelector("#online");
  assert.match(await english.textContent("#online-count"),/^~[0-9]+ online$/);
  await lobbyFits(english);
  assert.equal(await english.textContent("#help .nav-label"),"How to play");
  await english.getByRole("button",{name:"Sign in",exact:true}).waitFor();
  await audit(english,"English mobile lobby");
  await english.tap("#help");
  await english.waitForSelector("#guide[open]");
  assert.equal(await english.textContent("#guide-title"),"How to play");
  assert.match(await english.textContent("#score-rule"),/10 base points.*0\.5 per second, up to 4 points/);
  assert.match(await english.textContent("#hardcore-score-rule"),/10 points per second/);
  await english.tap("#guide [data-close]");
  await english.tap("#open-shop");
  await english.waitForSelector("#shop-preview canvas");
  assert.ok(await english.isDisabled("#shop-buy"));
  await audit(english,"English guest shop from lobby");
  for (const [width,height] of [[390,844],[320,568],[740,360],[320,650]]) {
    await english.setViewportSize({width,height});
    await catDialogFits(english,"#shop");
    await english.tap("#shop-rewards summary");
    assert.ok(await english.locator("#shop-items").evaluate(grid=>grid.clientHeight >= grid.firstChild.offsetHeight),
      "expanding coin rewards collapsed the shop catalog");
    await english.tap("#shop-rewards summary");
  }
  for (const [part,count] of [["gear",20],["fur",13],["mark",9],["mood",11],["palette",11]]) {
    await english.tap('#shop-filters [data-filter="'+part+'"]');
    assert.equal(await english.getAttribute('#shop-filters [aria-pressed="true"]',"data-filter"),part);
    const cards = english.locator("#shop-items button");
    const ids = await cards.evaluateAll(items=>items.map(item=>item.dataset.item));
    assert.equal(ids.length,count);
    assert.equal(new Set(ids).size,count);
    if (part === "gear") {
      assert.deepEqual([...new Set(ids.map(id=>id.split(":")[0]))].sort(),["effect","glasses","hand","head","neck"]);
    } else assert.ok(ids.every(id=>id.startsWith(part+":")));
    const images = await cards.evaluateAll(items=>items.map(item=>item.querySelector("canvas").toDataURL()));
    assert.equal(new Set(images).size,count,part+" thumbnails should be distinct");
    assert.doesNotMatch(await english.textContent("#shop"),/[가-힣]|undefined/);
    await cards.last().tap();
    const [slotName,value] = ids.at(-1).split(":");
    for (const slot of part==="palette" ? ["hat","frame","lens","accent"] : [slotName]) {
      await english.waitForSelector('#shop-preview [data-'+slot+'="'+value+'"]');
    }
    assert.ok(await english.locator("#shop-preview").evaluate(el=>el.getBoundingClientRect().top >= 0),
      "browsing the catalog pushed the preview above the screen");
    assert.ok(await english.isDisabled("#shop-buy"));
    await catDialogFits(english,"#shop");
  }
  await audit(english,"narrow palette preview");
  await english.tap("#shop [data-close]");
  await english.waitForSelector("#open-shop:focus");
  assert.equal(await english.locator("dialog[open]").count(),0,"closing the lobby shop opened the wardrobe");
  await english.tap("#quick");
  await matchChoices(english,true);
  assert.equal(await english.textContent("#join-any-label"),"Join an open room");
  assert.match(await english.textContent("#find"),/Find opponents/);
  await audit(english,"English public match choices");
  await english.tap("#find");
  await english.waitForSelector("#settings");
  assert.ok(await english.isHidden("#join-any"));
  assert.equal(await english.textContent("#start"),"Find opponents");
  await audit(english,"English public match settings");
  const matchSizes = [[320,480],[320,568],[568,320],[653,280],[740,360],[800,600]];
  for (const [width,height] of matchSizes) {
    await english.setViewportSize({width,height});
    await fits(english);
    assert.ok(await english.locator("#settings-scroll").evaluate(el=>el.scrollHeight <= el.clientHeight+1),
      "public match hides board options at "+width+"×"+height);
  }
  await english.setViewportSize({width:320,height:568});
  await english.tap("#settings-back");
  await matchChoices(english,true);
  await english.evaluate(() => {
    const dialog = document.getElementById("match-dialog");
    dialog.addEventListener("close", () => dialog.dataset.closed = "yes", {once:true});
  });
  await english.tap("#join-any");
  await english.getByText("No open rooms right now.").waitFor();
  assert.equal(await english.getAttribute("#match-dialog","data-closed"),null);
  assert.equal(await english.textContent("#join-any-label"),"Try again");
  assert.ok(await english.isHidden("#room"));
  assert.ok(await english.isEnabled("#find"));
  await audit(english,"no open rooms on a small screen");
  assert.ok(await english.evaluate(async () => {
    const dialog = document.getElementById("match-dialog");
    await Promise.allSettled(dialog.getAnimations({subtree:true}).filter(anim=>
      anim.effect.getComputedTiming().endTime !== Infinity).map(anim=>anim.finished));
    const boxes = ["join-any","join-any-error","find"].map(id=>document.getElementById(id).getBoundingClientRect());
    return boxes.every((box,i)=>box.top>=0 && box.bottom<=innerHeight && box.height>0 &&
      boxes.slice(i+1).every(other=>other.top>=box.bottom || other.bottom<=box.top ||
        other.left>=box.right || other.right<=box.left));
  }), "empty message and fallback should fit without overlapping choices");
  await english.tap("#find");
  await english.check("#rules [value=hardcore]");
  await english.check('#party [value="4"]');
  await english.check("#levels [value=mega]");
  await english.tap("#start");
  await english.waitForSelector("#ready");
  await english.waitForSelector("#chat-privacy");
  assert.match(await english.textContent("#chat-privacy"),/Never share personal information/);
  assert.ok(await english.isHidden("#customize"));
  assert.ok(await english.isHidden("#open-shop"));
  assert.equal(await english.getAttribute("#room","data-rules"),"hardcore");
  assert.equal(await english.getAttribute("#seats","data-count"),"4");
  assert.match(await english.textContent("#waiting-info"),/100×100/);
  for (const [width,height] of matchSizes) {
    await english.setViewportSize({width,height});
    await fits(english);
    assert.ok(await english.locator("#waiting").evaluate(room=>{
      const controls = room.querySelectorAll(".rival, #ready, #switch-any, #room-settings, #start-ai");
      return controls.length === 8 && [...controls].every(el=>{
        const {top,bottom,height}=el.getBoundingClientRect();
        return top >= 0 && bottom <= innerHeight && height >= 40 && el.scrollWidth <= el.clientWidth+1;
      });
    }),"four-player waiting controls clipped at "+width+"×"+height);
    await english.tap("#start-ai");
    await english.waitForSelector("#confirm[open]");
    await english.press("#ai-level","End");
    assert.equal(await english.textContent("#ai-choice"),"Level 10 · Extreme");
    assert.ok(await english.locator("#confirm").evaluate(el=>
      el.scrollHeight <= el.clientHeight+1 && el.scrollWidth <= el.clientWidth+1));
    await english.keyboard.press("Escape");
    await english.waitForSelector("#confirm",{state:"hidden"});
  }
  await english.setViewportSize({width:320,height:568});
  await english.tap("#chat-jump");
  await english.fill("#chat-input","waiting draft");
  await english.tap("#chat-return");
  assert.equal(await english.inputValue("#chat-input"),"waiting draft");
  assert.equal(await english.evaluate(()=>window.scrollY),0);
  await english.tap("#leave");
  await english.waitForSelector("#lobby");
  await english.waitForSelector("#open-shop");
  await english.tap("#private");
  await english.waitForSelector("#private-login-hint");
  assert.match(await english.textContent("#private-login-hint"),/private/i);
  assert.ok(await english.isHidden("#match-dialog") && await english.isHidden("#join-dialog"));
  await audit(english,"mobile guest private sign-in");
  await english.keyboard.press("Escape");
  await english.setViewportSize({width:320,height:650});
  await language(english,"ko");
  assert.equal(await english.textContent("#help .nav-label"),"게임 방법");
  await english.reload();
  await english.waitForSelector('html[lang="ko"]');
  await language(english,"auto","en");
  await outfitLayers(english);
  await accessoryMotion(english);
  await english.context().close();
  assert.equal(await a.getAttribute("html","lang"),"ko");
  await wardrobe(a);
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

async function checkBubble(page, speaker, message) {
  const bubble = page.locator(speaker+" .cat-bubble");
  await bubble.waitFor();
  assert.equal(await bubble.textContent(),message);
  assert.equal(await bubble.locator("b").count(),0,"chat markup must stay plain text");
}

async function readyChat(a,b) {
  for (const page of [a,b]) {
    await page.waitForSelector("#chat-privacy");
    assert.match(await page.textContent("#chat-privacy"),/🔒\s*연락처, 주소, 비밀번호 등 개인정보를 공유하지 마세요\. 신고 시 대화 내용이 운영자에게 전달될 수 있어요\./);
    assert.equal(await page.locator("#chat-log > *").count(),0);
    assert.equal(await page.textContent("#chat-unread"),"");
    assert.ok(await page.isHidden("#chat-jump b"));
  }
  await b.fill("#chat-input","   ");
  assert.ok(await b.isDisabled("#chat-send"));
  await b.fill("#chat-input","가".repeat(121));
  assert.ok(await b.isDisabled("#chat-send"));
  assert.equal(await b.textContent("#chat-count"),"121/120");
  await b.fill("#chat-input","🐾".repeat(120));
  assert.ok(await b.isEnabled("#chat-send"));
  await b.fill("#chat-input","반가워요 🐾");
  await b.tap("#chat-send");
  await a.locator("#chat-log .p2").getByText("반가워요 🐾",{exact:true}).waitFor();
  await Promise.all([a,b].map(p=>checkBubble(p,"#seats .rival.p2","반가워요 🐾")));
  assert.equal(await b.inputValue("#chat-input"),"");
  await a.fill("#chat-input","준비 완료");
  await a.press("#chat-input","Enter");
  await b.locator("#chat-log .p1").getByText("준비 완료",{exact:true}).waitFor();
  await checkBubble(b,"#seats .rival.p1","준비 완료");
  assert.equal(await a.locator("#seats .win").count(),0);
  await audit(b,"mobile waiting chat");
}

async function playingChat(a,b) {
  assert.equal(await a.locator("#arena #chat-log > div").count(),2);
  await b.tap("#chat-toggle");
  await a.focus("#chat-input");
  await a.keyboard.type("1234 <b>go!</b>");
  assert.equal(await a.getAttribute('[data-tool="reveal"]',"aria-pressed"),"true");
  await a.keyboard.press("Enter");
  await b.waitForSelector("#chat-jump b");
  await Promise.all([a,b].map(p=>checkBubble(p,"#players .score.p1","1234 <b>go!</b>")));
  assert.equal(await b.textContent("#chat-jump b"),"1");
  await b.tap("#chat-jump");
  await b.waitForSelector("#chat-jump b",{state:"hidden"});
  await b.locator("#chat-log").getByText("1234 <b>go!</b>",{exact:true}).waitFor();
  assert.equal(await b.locator("#chat-log b").count(),0);
  assert.equal(await b.evaluate(()=>document.activeElement.id),"chat-input");
  await b.fill("#chat-input","👍");
  await b.tap("#chat-send");
  await a.locator("#chat-log .p2").getByText("👍",{exact:true}).waitFor();
  await checkBubble(a,"#players .score.p2","👍");
  assert.ok(!(await a.textContent("#events")).includes("👍"));
  await audit(b,"mobile game chat");
  await b.tap("#chat-return");
  assert.equal(await b.evaluate(()=>document.activeElement.id),"chat-jump");
  assert.equal(await b.evaluate(()=>window.scrollY),0);
  assert.ok(await a.isHidden("#chat-return"));
  console.log("PASS chat bubbles across ready and play, message limits, unread badge and keyboard isolation");
}

async function returnToWaiting(first, ...others) {
  const code = await first.textContent("#invite-code");
  await Promise.all([first,...others].map(p=>p.waitForSelector("#result")));
  await first.click("#return-waiting");
  await first.waitForSelector("#ready");
  // Opening the waiting room must not dismiss someone else's scorecard.
  await Promise.all(others.map(async p=>{
    assert.ok(await p.isVisible("#result"));
    await p.click("#return-waiting");
    await p.waitForSelector("#ready");
  }));
  for (const p of [first,...others]) {
    assert.equal(await p.textContent("#invite-code"),code);
    assert.ok(await p.isHidden("#arena"));
    assert.ok(await p.isHidden("#countdown"));
    assert.equal(await p.locator("#seats .win, #seats .bot-ready").count(),0);
  }
}

async function startTogether(players) {
  await Promise.all(players.map(p=>p.click("#ready")));
  if (emulator) {
    // Both servers can retry writes at readiness and again at the countdown
    // deadline. Give each transition its own wait. A coalesced snapshot may
    // already show the board by the time the last browser catches up.
    await Promise.all(players.map(p=>p.waitForSelector("#countdown:visible, #tools:visible")));
  }
}

async function changeSettings(p, mode, count, level) {
  await p.click("#room-settings");
  await p.waitForSelector("#room-settings-dialog");
  await p.selectOption("#room-game-mode",mode);
  await p.selectOption("#room-capacity",String(count));
  await p.selectOption("#room-level",level);
  await fits(p);
  await audit(p,p.viewportSize().width < 500 ? "mobile room settings" : "room settings");
  await p.click("#room-settings-save");
  await p.waitForSelector("#room-settings-dialog",{state:"hidden"});
  await p.waitForSelector('#room[data-rules="'+mode+'"] #seats[data-count="'+count+'"]');
}

async function audioSettings(browser,base) {
  for (const mobile of [false,true]) {
    const p = await open(browser,base,mobile,mobile ? "en-US" : "ko-KR");
    try {
      // Instrument the real audio nodes only in these isolated contexts.
      // Install before reload to catch output before the first gesture.
      await p.addInitScript(()=>{
        window.audioStarts = {loops:0,effects:0};
        for (const type of [OscillatorNode,AudioBufferSourceNode]) {
          const start = type.prototype.start;
          type.prototype.start = function(...args) {
            const result = start.apply(this,args);
            if (this.context instanceof OfflineAudioContext) return result;
            if (this.loop) window.audioStarts.loops++;
            else window.audioStarts.effects++;
            return result;
          };
        }
      });
      if (mobile) {
        await p.setViewportSize({width:320,height:568});
        await p.evaluate(()=>localStorage.setItem("mms:muted","true"));
      }
      const press = selector => mobile ? p.tap(selector) : p.click(selector);
      const effectCount = () => p.evaluate(()=>window.audioStarts.effects);
      // UI sounds use one oscillator in all three styles. Count starts so
      // duplicate events from labels, icons or old click handlers fail too.
      const checkSound = async (selector,expected = 1,key) => {
        const before = await effectCount();
        if (key) await p.press(selector,key);
        else await press(selector);
        assert.equal(await effectCount()-before,expected,"sound count for "+selector);
      };
      const dialog = p.locator("#sound-settings[open]");
      const show = async () => {
        await press("#sound");
        await dialog.waitFor();
        await fits(p);
        assert.ok(await dialog.evaluate(el=>el.scrollWidth<=el.clientWidth+1),"audio settings overflow");
      };
      const close = async () => {
        await press("#sound-settings [data-close]");
        await dialog.waitFor({state:"hidden"});
      };
      const reload = async () => {
        await p.reload();
        await p.waitForSelector("#online");
        assert.deepEqual(await p.evaluate(()=>window.audioStarts),{loops:0,effects:0},"audio before user gesture");
        await show();
      };
      const read = () => p.evaluate(()=>{
        const byID = id => document.getElementById(id);
        return {
          muted:byID("audio-mute").getAttribute("aria-pressed"),
          effects:byID("effects-toggle").checked, music:byID("music-toggle").checked,
          effectsVolume:byID("effects-volume").valueAsNumber, musicVolume:byID("music-volume").valueAsNumber,
          style:byID("effect-style").value, track:byID("music-track").value
        };
      });
      await reload();
      if (mobile) {
        assert.doesNotMatch(await dialog.innerText(),/[가-힣]|undefined/);
        assert.equal((await read()).muted,"true","legacy mute was lost");
        assert.deepEqual(await p.evaluate(()=>window.audioStarts),{loops:0,effects:0});
        await press("#audio-mute");
      } else assert.match(await dialog.innerText(),/효과음/);
      assert.equal(await effectCount(),1,"first active button should play once");
      await p.waitForFunction(()=>window.audioStarts.loops>0);
      const defaults = await read();
      assert.equal(defaults.muted,"false");
      assert.ok(defaults.effects && defaults.music && defaults.effectsVolume>0 &&
        defaults.musicVolume>0 && defaults.musicVolume<=50);
      assert.equal(defaults.style,"classic");
      assert.equal(defaults.track,"auto");
      await audit(p,mobile ? "English mobile audio settings" : "desktop audio settings");
      const custom = {...defaults,effectsVolume:40,musicVolume:80,style:mobile ? "arcade" : "bubble",
        track:mobile ? "terrace" : "orbit",music:false};
      await p.fill("#effects-volume","40");
      await p.fill("#music-volume","80");
      await p.selectOption("#effect-style",custom.style);
      await p.selectOption("#music-track",custom.track);
      await p.press("#music-toggle","Space");
      assert.deepEqual(await read(),custom);
      await close();
      if (mobile) await language(p,"ko");
      await reload();
      assert.match(await dialog.innerText(),/효과음/);
      assert.deepEqual(await read(),custom,"audio preferences changed on reload");
      await checkSound('#sound-settings [data-cue="mine"]',2);
      assert.equal(await p.evaluate(()=>window.audioStarts.loops),0,"effect preview restarted disabled music");
      await checkSound("#sound-settings [data-close]");
      await checkSound("#tip",1,"Enter");
      await checkSound("#quick");
      await checkSound("#find");
      await checkSound('#party input[value="3"]');
      await checkSound("#settings-back");
      await checkSound("#match-dialog [data-close]");
      await checkSound("#customize");
      await checkSound('#cat-menu [data-tab="head"]');
      await checkSound('#head input[value="cap"]');
      await checkSound("#cat-stage");
      await checkSound("#cat-shop");
      await checkSound('#shop-filters [data-filter="fur"]');
      await checkSound('#shop-items button:nth-child(2) canvas');
      await checkSound("#shop [data-close]");
      await checkSound("#customizer [data-close]");
      await show();
      await p.fill("#effects-volume","0");
      await checkSound("#sound-settings [data-close]",0);
      await checkSound("#sound",0);
      await p.fill("#effects-volume","40");
      await checkSound("#effects-toggle",0,"Space");
      await checkSound("#sound-settings [data-close]",0);
      await checkSound("#tip",0);
      await checkSound("#sound",0);
      await p.press("#music-toggle","Space");
      await p.waitForFunction(()=>window.audioStarts.loops>0);
      const musicOnly = {...custom,effects:false,music:true};
      assert.deepEqual(await read(),musicOnly);
      await press("#audio-mute");
      await close();
      await reload();
      assert.deepEqual(await read(),{...musicOnly,muted:"true"});
      assert.deepEqual(await p.evaluate(()=>window.audioStarts),{loops:0,effects:0});
      await press("#audio-reset");
      assert.deepEqual(await read(),defaults);
      await p.keyboard.press("Escape");
      await dialog.waitFor({state:"hidden"});
      await reload();
      assert.deepEqual(await read(),defaults,"reset was not saved");
      await p.waitForFunction(()=>window.audioStarts.loops === 1);
      assert.match(await p.textContent("#music-status"),/옥상 카페/);
      if (mobile) await p.selectOption("#music-track","terrace");
      await close();
      await press("#practice");
      await press("#start");
      await p.waitForSelector(".cell");
      await checkSound('.cell.open.zero',0);
      await checkSound('[data-tool="flag"]');
      await checkSound('.cell:not(.open)',2);
      await checkSound("#swipe-mode");
      await show();
      assert.match(await p.textContent("#music-status"),mobile ? /옥상 카페/ : /별빛 순찰대/);
      if (!mobile) await p.waitForFunction(()=>window.audioStarts.loops === 2);
      await close();
      await press("#leave");
      await press("#confirm-submit");
      await p.waitForSelector("#lobby");
      if (!mobile) await p.waitForFunction(()=>window.audioStarts.loops === 3);
      assert.equal(await p.evaluate(()=>window.audioStarts.loops),mobile ? 1 : 3,"unexpected music restart");
    } finally {
      await p.context().close();
    }
  }
  console.log("PASS audio gesture, mute, separate music and effects, button and tile sounds, preview, preferences and reset");
}

async function checkCountdown(a,b) {
  async function setMute(muted) {
    await b.tap("#sound");
    await b.waitForSelector("#sound-settings[open]");
    assert.equal(await b.getAttribute("#audio-mute","aria-pressed"),String(!muted));
    await b.tap("#audio-mute");
    assert.equal(await b.getAttribute("#audio-mute","aria-pressed"),String(muted));
    await b.tap("#sound-settings [data-close]");
    await b.waitForSelector("#sound-settings",{state:"hidden"});
  }
  await setMute(true);
  // Record the UI transitions in each tab so a busy test runner cannot
  // miss an entire second between Playwright calls.
  const watching = await Promise.all([a,b].map(p=>p.evaluateHandle(()=>{
    const countdown = document.getElementById("countdown");
    const number = document.getElementById("countdown-number");
    const digits = [], chimes = [];
    // Classic chimes use one oscillator per digit. Ignore background loops
    // and the separate sound that plays when the board opens.
    const source = OscillatorNode.prototype, start = source.start;
    source.start = function(...args) {
      if (!(this.context instanceof OfflineAudioContext) && countdown.getClientRects().length) chimes.push(number.textContent.trim());
      return start.apply(this,args);
    };
    const observer = new MutationObserver(()=>{
      if (!countdown.getClientRects().length) return;
      const digit = number.textContent.trim();
      if (digit && digit !== digits.at(-1)) digits.push(digit);
    });
    observer.observe(countdown,{attributes:true,characterData:true,childList:true,subtree:true});
    return () => {
      observer.disconnect();
      source.start = start;
      return {digits,chimes};
    };
  })));
  await b.click("#ready");
  await Promise.all([a,b].map(async (p,i)=>{
    await p.waitForSelector("#countdown");
    assert.ok(await p.isHidden("#arena"));
    assert.ok(await p.isEnabled("#ready"));
    await fits(p);
    await p.waitForSelector("#arena #chat-input");
    const {digits,chimes} = await watching[i].evaluate(finish=>finish());
    await watching[i].dispose();
    assert.deepEqual(digits,["3","2","1"]);
    assert.deepEqual(chimes,p===a ? digits : []);
  }));
  await setMute(false);
}

// Small fields must fit both axes at 100%. Expert fills the width, and
// Giant and Mega show 16 columns at the same scale as Expert.
async function defaultBoard(p, columns, rows = columns, centered = true) {
  await p.waitForFunction(([columns,rows,centered])=>{
    const v = document.getElementById("viewport");
    const grid = document.getElementById("board").getBoundingClientRect();
    if (!v.clientWidth || !v.clientHeight || document.getElementById("zoom-level").textContent !== "100%") return false;
    if (columns <= 16 && rows <= 16) {
      const frame = v.getBoundingClientRect();
      const unit = Math.min(v.clientWidth/columns,v.clientHeight/rows);
      return document.getElementById("board-nav").hidden &&
        v.scrollWidth <= v.clientWidth+1 && v.scrollHeight <= v.clientHeight+1 &&
        Math.abs(grid.width-unit*columns) < 1 && Math.abs(grid.height-unit*rows) < 1 &&
        Math.abs(grid.left+grid.width/2-frame.left-frame.width/2) < 1 &&
        grid.top >= frame.top+v.clientTop-1 && grid.bottom <= frame.bottom-v.clientTop+1;
    }
    return Math.abs(grid.width / Math.max(1,columns/16) - v.clientWidth) < 1 &&
      (!centered || Math.abs(v.scrollLeft + (v.clientWidth-v.scrollWidth)/2) < 2 &&
        Math.abs(v.scrollTop + (v.clientHeight-v.scrollHeight)/2) < 2);
  },[columns,rows,centered]);
}

async function wheelZoom(p) {
  const view = p.locator("#viewport"), board = p.locator("#board");
  // At 100% the grid may be narrower than the viewport on a laptop.
  const start = await board.boundingBox();
  const x = Math.round(start.x + start.width*.4), y = Math.round(start.y + start.height*.61);
  await p.mouse.move(x,y);
  await p.keyboard.down("Control");
  await p.mouse.wheel(0,-120);
  await p.waitForFunction(w=>document.getElementById("board").clientWidth>w+1,start.width);
  const zoomed = await board.boundingBox();
  const factor = zoomed.width/start.width;
  assert.ok(Math.abs(x-zoomed.x - (x-start.x)*factor)<2 && Math.abs(y-zoomed.y - (y-start.y)*factor)<2,
    "Ctrl+wheel moved the tile under the pointer");
  await p.mouse.wheel(0,60);
  await p.keyboard.up("Control");
  await p.waitForFunction(w=>document.getElementById("board").clientWidth<w-1,zoomed.width);
  const before = await board.boundingBox(), top = await view.evaluate(v=>v.scrollTop);
  await p.mouse.wheel(0,60);
  await p.waitForFunction(top=>document.getElementById("viewport").scrollTop>top,top);
  assert.equal((await board.boundingBox()).width,before.width,"plain wheel changed zoom");
  assert.ok(await p.locator(".hud").evaluate(el=>el.dispatchEvent(new WheelEvent("wheel",
    {bubbles:true,cancelable:true,ctrlKey:true,deltaY:-120}))),"intercepted browser zoom outside the grid");
  await p.click("#zoom");
  await defaultBoard(p,12);
}

async function signOut(p) {
  await p.click("#account");
  await p.click("#logout");
  await p.waitForSelector("#profile",{state:"hidden"});
}

async function play(a,b,secondBase) {
  // Dismissing the member gate must not send a later, unrelated login into
  // a private room. Register the guest's existing look, then use the invite.
  await b.tap("#private");
  await b.waitForSelector("#private-login-hint");
  assert.ok(await b.isVisible("#private-gate"));
  assert.ok(await b.isHidden("#match-dialog"));
  await b.keyboard.press("Escape");
  await b.tap("#account");
  await b.waitForSelector("#auth");
  assert.ok(await b.isHidden("#private-login-hint"));
  await b.tap("#switch-auth");
  await verify(b,"invited");
  await b.waitForSelector("#auth",{state:"hidden"});
  assert.ok(await b.isHidden("#match-dialog") && await b.isHidden("#private-gate"));
  await signOut(b);

  await a.click("#private");
  await matchChoices(a,false);
  await audit(a,"private match choices");
  await a.click("#join");
  await a.waitForSelector("#code");
  await a.click("#join-back");
  await matchChoices(a,false);
  await a.click("#create");
  await a.click("#settings-back");
  await matchChoices(a,false);
  await a.click("#create");
  await audit(a,"board settings");
  await a.click("#start");
  await a.waitForSelector("#ready");
  await audit(a,"waiting room");
  const code = await a.textContent("#invite-code");
  assert.match(code,/^[A-Z0-9]{6}$/);
  await b.goto(secondBase+"/?room="+code);
  await b.waitForSelector("#private-login-hint");
  assert.ok(await b.isHidden("#join-form") && await b.isHidden("#match-dialog"));
  assert.equal(new URL(b.url()).search,"");
  await audit(b,"invitation sign-in");
  await verify(b,"invited");
  await b.waitForSelector("#join-form");
  await audit(b,"join by code");
  assert.equal(await b.inputValue("#code"),code);
  await b.click("#join-form .primary");
  await a.waitForSelector('.rival.p2 [data-hat="mint"][data-glasses="round"]');
  await b.waitForSelector('.rival.p1 [data-hat="rose"][data-glasses="shades"]');
  await readyChat(a,b);
  await a.click("#ready");
  await a.fill("#chat-input","draft");
  await checkCountdown(a,b);
  assert.equal(await a.inputValue("#chat-input"),"draft");
  assert.equal(await a.evaluate(()=>document.activeElement.id),"chat-input");
  await a.fill("#chat-input","");
  for (const page of [a,b]){
    await page.waitForSelector("#arena .cell.start");
    assert.ok(await page.isVisible("#pool-limit"));
    assert.match(await page.textContent("#pool"),/^(?:[0-3]\.\d|4\.0)$/);
    assert.match(await page.textContent("#pool-limit"),/^\s*\/\s*4\s*$/);
    assert.equal(await page.textContent("#multiplier"),"콤보 ×1.0");
    assert.ok(await page.isHidden("#customize"));
    assert.ok(await page.isHidden("#open-shop"));
    assert.equal(await page.locator(".cell").count(),144);
    assert.ok(await page.locator(".cell.open").count()>=9);
    assert.ok(await page.isVisible(".cell.zero.start[data-i='78']"));
    assert.equal(await page.locator(".cell.mine").count(),0);
    await defaultBoard(page,12);
    await fits(page);
    await audit(page,page === a ? "desktop game" : "mobile game");
  }
  await wheelZoom(a);
  await b.waitForSelector('#players .p1 [data-hat="rose"][data-glasses="shades"][data-fur="tortie"][data-right="fish"]');
  await a.waitForSelector('#players .p2 [data-hat="mint"][data-glasses="round"]');
  await playingChat(a,b);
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
  assert.match(await b.textContent("#chat-privacy"),/Never share personal information/);
  assert.equal(await b.getAttribute("#chat-input","placeholder"),"Type a message");
  assert.equal(await b.locator("#chat-log .p1 bdi:last-child").first().textContent(),"준비 완료");
  assert.ok(await b.isVisible(".cell.question"));
  assert.match(await b.textContent("#room-title"),/Normal/);
  assert.equal(await b.textContent("#multiplier"),"Combo ×1.0");
  await b.tap('[data-tool="reveal"]');
  await b.tap(".cell.zero.start[data-i='78']");
  await b.tap(".cell.zero.start[data-i='78']");
  await b.getByText("No more tiles to open here.").waitFor();
  await language(b,"auto","ko");
  await restartDuringPlay(a,b,flag,question);
  await a.reload();
  await a.waitForSelector(".cell.flag");
  for (const p of [a,b]) assert.equal(await p.locator("#chat-log > div").count(),4);
  assert.equal(await a.locator(".cat-bubble").count(),0,"reloading chat history replayed a bubble");
  await a.focus(".cell[data-i='"+(question-1)+"']");
  await a.keyboard.press("ArrowRight");
  await a.keyboard.press("f");
  await a.waitForSelector(".cell.flag[data-i='"+question+"']");
  const original = b.viewportSize();
  await b.setViewportSize({width:320,height:568});
  await defaultBoard(b,12);
  assert.ok(await b.locator("#pool-panel").evaluate(panel=>{
    const row = panel.querySelector(".pool");
    const limit = panel.querySelector("#pool-limit").getBoundingClientRect();
    const combo = panel.querySelector("#multiplier").getBoundingClientRect();
    return panel.scrollWidth <= panel.clientWidth+1 && row.scrollWidth <= row.clientWidth+1 &&
      limit.width > 0 && combo.width > 0 && (limit.right <= combo.left || limit.bottom <= combo.top);
  }),"Normal bonus and multiplier overlap on a short phone");
  await b.tap("#zoom");
  await b.waitForSelector("#board-nav");
  assert.ok(await b.evaluate(()=>{
    const box=document.getElementById("viewport");
    return box.scrollWidth>box.clientWidth;
  }));
  await b.tap("#zoom");
  await defaultBoard(b,12);
  await b.setViewportSize(original);
  await defaultBoard(b,12);
  await b.tap("#resign");
  await audit(b,"resign");
  await b.tap("#confirm-submit");
  await a.waitForSelector("#result-title.win");
  await b.waitForSelector("#result-title.loss");
  assert.equal(await a.textContent("#result-coins-label:visible"),"1위 · +6코인");
  assert.ok(await b.isHidden("#result-coins"));
  await audit(b,"mobile result");
  await audit(a,"desktop result");
  assert.equal(await a.locator(".cell.mine").count(),25);
  await a.click("#return-waiting");
  await a.waitForSelector("#waiting #ready");
  await a.fill("#chat-input","한 판 더?");
  await a.press("#chat-input","Enter");
  await b.locator("#chat-log").getByText("한 판 더?", {exact:false}).waitFor();
  assert.ok(await b.isVisible("#result-title.loss"));
  await b.fill("#chat-input","좋아요");
  await b.press("#chat-input","Enter");
  await a.locator("#chat-log").getByText("좋아요", {exact:false}).waitFor();
  await b.click("#return-waiting");
  await b.waitForSelector("#ready");
  assert.equal(await b.textContent("#invite-code"), code);
  assert.equal(await b.locator("#chat-log > div").count(),6);
  await startTogether([a,b]);
  await a.waitForSelector("#tools");
  assert.equal(await a.locator("#chat-log > div").count(),6);
  assert.equal(await a.locator(".cell.flag").count(),0);
  await a.click("#leave");
  await a.click("#confirm-submit");
  await a.waitForSelector("#lobby");
  await b.waitForSelector("#result-title.win");
  await b.fill("#chat-input","old opponent");
  await a.click("#private");
  await a.click("#join");
  await a.fill("#code",code);
  await a.click("#join-form .primary");
  for (const page of [a,b]) {
    await page.waitForSelector("#ready");
    assert.equal(await page.inputValue("#chat-input"),"");
    assert.equal(await page.locator("#chat-log > div").count(),0);
  }
  for (const page of [a,b]) {
    await page.click("#leave");
    await page.waitForSelector("#lobby");
  }
  await signOut(b);
  console.log("PASS private guest gate, invitation after sign-in, 3-2-1 countdown, private marks, reconnect, touch, keyboard and return to waiting");
}

async function practice(p) {
  await p.click("#practice");
  assert.ok(await p.isHidden("#settings-back") && await p.isHidden("#party"));
  await p.click("#start");
  await p.waitForSelector(".cell");
  const original = p.viewportSize(), desktop = {width:1280,height:768};
  await defaultBoard(p,8);
  await p.setViewportSize(desktop);
  await defaultBoard(p,8);
  await p.setViewportSize(original);
  await defaultBoard(p,8);
  await audit(p,"practice");
  assert.ok(await p.isHidden("#help"));
  assert.ok(await p.isHidden("#chat") && await p.isHidden("#chat-jump"));
  assert.equal(await p.locator(".cell").count(),64);
  assert.ok(await p.isHidden("#pool-panel"));
  assert.ok(await p.isVisible("#practice-panel") && await p.isHidden("#pool-limit"));
  const target = await p.locator(".cell:not(.open)").first().getAttribute("data-i");
  await p.click(".cell[data-i='"+target+"']");
  await p.waitForSelector(".cell.open[data-i='"+target+"']");
  if (!await p.isVisible("#result")){
    await p.click("#resign");
    await p.click("#confirm-submit");
  }
  await p.click("#rematch");
  await p.waitForSelector("#tools");
  assert.ok(await p.isHidden("#countdown"));
  await resign(p);
  await p.click("#back");
  await p.waitForSelector("#lobby");
  await p.click("#practice");
  assert.match(await p.textContent("#levels"),/16×30/);
  assert.match(await p.textContent("#levels"),/48×64/);
  await p.check("#levels [value=expert]");
  await p.click("#start");
  await p.waitForSelector("[data-pan=down]:enabled");
  await defaultBoard(p,16,30);
  assert.equal(await p.textContent("#map-size"),"16 × 30");
  const map = await p.locator("#minimap").boundingBox();
  assert.ok(Math.abs(map.width/map.height - 16/30)<.01,"portrait minimap is stretched");
  assert.equal(await p.locator("#board-nav [data-pan]:visible").count(),2);
  await p.tap("#map-jump");
  await p.waitForSelector("#map-dialog #map");
  await audit(p,"mobile board map");
  const enlarged = await p.locator("#minimap").boundingBox();
  assert.ok(enlarged.width > map.width && Math.abs(enlarged.width/enlarged.height - 16/30)<.01);
  await p.tap("#map",{position:{x:15,y:15}});
  await p.waitForSelector("[data-pan=up]:disabled");
  await p.tap("#recenter");
  await p.tap("#map-return");
  await p.waitForSelector("#map-panel #map");
  await defaultBoard(p,16,30);
  const offset = () => p.locator("#viewport").evaluate(v=>v.scrollTop);
  const beforePan = await offset();
  await p.tap("[data-pan=down]");
  await p.waitForSelector("[data-pan=down]:disabled");
  assert.ok(await offset() > beforePan);
  assert.equal(await p.textContent("[data-pan=down]"),"0");
  assert.equal(await p.locator(".cell.open.p1").count(),0,"navigation opened a cell");
  await p.click("#recenter");

  // Hold a press, then fill the side log. Neither action should displace
  // the grid under the pointer, even when the sidebar becomes taller.
  await p.setViewportSize(desktop);
  await defaultBoard(p,16,30);
  await p.click("#recenter");
  const top = () => p.locator("#viewport").evaluate(v=>v.getBoundingClientRect().top);
  const initial = await top();
  for (let k = 0; k < 10; k++) {
    const index = await p.evaluate(()=>{
      const r = document.getElementById("viewport").getBoundingClientRect();
      return [...document.querySelectorAll(".cell:not(.open)")].find(node=>{
        const b = node.getBoundingClientRect();
        return b.left>r.left+6 && b.right<r.right-6 && b.top>r.top+6 && b.bottom<r.bottom-6;
      }).dataset.i;
    });
    const target = '.cell[data-i="'+index+'"]';
    const box = await p.locator(target).boundingBox();
    await p.mouse.move(box.x+box.width/2,box.y+box.height/2);
    await p.mouse.down();
    assert.deepEqual(await p.locator(target).boundingBox(),box,"tile shifted while pressed");
    await p.mouse.up();
    await p.waitForSelector(target+".open");
    await p.waitForSelector("#stun",{state:"hidden"});
    assert.equal(await top(),initial,"revealing a cell shifted the grid");
    assert.equal(await p.locator("#events li").count(),k+2,"lost the previous visible event tail");
  }
  await resign(p);
  await p.click("#back");
  await p.waitForSelector("#lobby");
  for (const [level,columns,rows] of [["hard",16,16],["giant",48,64]]) {
    await p.setViewportSize(original);
    await p.click("#practice");
    await p.check("#levels [value="+level+"]");
    await p.click("#start");
    await p.waitForSelector("#tools");
    await defaultBoard(p,columns,rows);
    if (level === "hard") {
      // Turning the phone constrains the board by height, even at 16×16.
      await p.setViewportSize({width:740,height:360});
      await defaultBoard(p,columns,rows);
      const grid = await p.locator("#board").boundingBox();
      assert.ok(grid.y >= 0 && grid.y+grid.height <= 360,"landscape board clipped on screen");
      await p.tap("#zoom");
      await p.waitForSelector("#board-nav");
      await p.tap("#zoom");
      await defaultBoard(p,columns,rows);
    }
    await p.setViewportSize(desktop);
    await defaultBoard(p,columns,rows);
    await p.click("#leave");
    await p.click("#confirm-submit");
    await p.waitForSelector("#lobby");
  }
  await p.setViewportSize(original);
  console.log("PASS practice, full small boards, Expert width, centered Giant and stable grid while opening cells");
}

async function swipeControls(browser, base) {
  const p = await open(browser,base,true,"en-US");
  await p.setViewportSize({width:320,height:740});
  const entry = await p.locator('script[src$="/app.js"]').evaluate(script=>script.src);
  const root = new URL(".",entry);
  assert.match(root.pathname,/^\/static\/[0-9a-f]{32}\/$/);
  const resources = await p.evaluate(()=>performance.getEntriesByType("resource").map(r=>r.name));
  for (const name of ["controls.css","board.js","i18n.js","en.js","avatar.js",
      "assets/MMSInterface-Bold.woff2","assets/MMSInterface.woff2","assets/duel.webp"]) {
    const urls = resources.filter(url=>url.endsWith("/"+name));
    assert.equal(urls.length,1,name+" should load exactly once");
    const path = new URL(urls[0]).pathname;
    assert.match(path,/^\/static\/[0-9a-f]{32}\//);
    assert.ok(!path.startsWith(root.pathname),name+" must survive an entry-only release");
  }
  assert.ok(!resources.some(url => url.includes("/assets/Galmuri11")), "full fonts loaded on first visit");
  const icons = await p.evaluate(async url=>{
    const {picture} = await import(url);
    return ["coin","flag","mine","trophy"].map(name=>picture(name).src);
  },resources.find(url=>url.endsWith("/ui.js")));
  for (const url of icons) {
    assert.ok(resources.includes(url),"dynamic icon requested a second URL for "+url);
    assert.ok(!new URL(url).pathname.startsWith(root.pathname));
  }
  // An uncommon name can still use either weight of the full Korean font.
  const fallback = await p.evaluate(async () => {
    const sample = document.createElement("div");
    for (const weight of ["400","700"]) {
      const span = document.createElement("span");
      span.style.fontWeight = weight;
      span.textContent = "뷁쀍";
      sample.append(span);
    }
    document.body.append(sample);
    sample.getBoundingClientRect();
    await document.fonts.ready;
    sample.remove();
    return [...document.fonts].filter(f => f.family === "Galmuri" && f.status === "loaded").map(f => f.weight).sort();
  });
  assert.deepEqual(fallback,["400","700"]);
  assert.ok(await p.isHidden("#client-update"));
  await p.tap("#practice");
  await p.check("#levels [value=mega]");
  await p.tap("#start");
  await p.waitForSelector("#swipe-mode");
  assert.equal(await p.getAttribute("#swipe-mode","aria-checked"),"false");
  const cdp = await p.context().newCDPSession(p);
  async function pinch(hold) {
    const tile = await p.locator('.cell[data-i="5050"]').boundingBox();
    const x = tile.x+tile.width/2, y = tile.y+tile.height/2;
    const touch = (type,points)=>cdp.send("Input.dispatchTouchEvent",
      {type,touchPoints:points.map((dx,id)=>({id,x:x+dx,y}))});
    const width = await p.locator("#board").evaluate(el=>el.clientWidth);
    await touch("touchStart",[0]);
    if (hold) await p.waitForSelector("#swipe-wheel");
    await touch("touchStart",[0,60]);
    await touch("touchMove",[-25,85]);
    await p.waitForFunction(w=>document.getElementById("board").clientWidth>w*1.3,width);
    await touch("touchEnd",[]);
    assert.ok(await p.isHidden("#swipe-wheel") && await p.isHidden("#swipe-tip"));
    assert.equal(await p.evaluate(()=>visualViewport.scale),1,"pinch zoomed the whole page");
    await p.tap("#zoom");
    await defaultBoard(p,100,100,false);
    assert.equal(await p.locator(".cell.open.p1,.cell.mine,.cell.flag,.cell.question").count(),0);
  }
  await pinch(false);
  // Zoom out to the full 100 columns. A tap here should only magnify the
  // selected area. Even a covered tile must not send a move.
  await p.locator("#viewport").evaluate(v=>{
    const r = v.getBoundingClientRect();
    for (let i=0; i<5; i++) v.dispatchEvent(new WheelEvent("wheel",{
      ctrlKey:true,deltaY:240,clientX:r.left+r.width/2,clientY:r.top+r.height/2,cancelable:true
    }));
  });
  await p.waitForFunction(()=>{
    const v=document.getElementById("viewport");
    return v.scrollWidth === v.clientWidth;
  });
  await p.tap("#board",{position:{x:72,y:90}});
  await defaultBoard(p,100,100,false);
  assert.equal(await p.locator(".cell.open.p1,.cell.mine,.cell.flag,.cell.question").count(),0);
  await p.tap("#swipe-mode");
  await p.waitForSelector("#swipe-guide");
  assert.equal(await p.textContent("#toast"),"Swipe or hold a tile to show the wheel.");
  await fits(p);
  await audit(p,"mobile swipe controls");
  await p.setViewportSize({width:540,height:300});
  await defaultBoard(p,100,100,false);
  await fits(p);
  assert.ok(await p.locator("#board-nav [data-pan] span").evaluateAll(spans=>
    spans.length === 4 && spans.every(el=>el.clientHeight <= 16 && el.textContent.length === 2)),
    "the remaining row or column count wrapped in landscape");
  assert.ok(await p.locator("#swipe-guide").evaluate(el=>el.scrollWidth <= el.clientWidth+1 &&
    [...el.children].every(item=>item.scrollWidth <= item.clientWidth+1)),
    "swipe labels clipped in landscape");
  await p.tap("#map-jump");
  await p.waitForSelector("#map-dialog #map");
  await p.keyboard.press("Escape");
  await p.waitForSelector("#map-panel #map");
  await p.setViewportSize({width:320,height:740});
  await p.reload();
  await p.waitForSelector("#swipe-guide");
  assert.equal(await p.getAttribute("#swipe-mode","aria-checked"),"true");
  await pinch(true);
  await p.tap("#zoom");

  // Exercise real touch capture, native click synthesis and pointercancel.
  async function slide(tile, dx, dy, action, {hold=false,cancel=false,center=false,panTo} = {}) {
    const box = await p.locator(tile).boundingBox();
    const x = box.x + box.width/2, y = box.y + box.height/2;
    const move = (mx,my)=>cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:x+mx,y:y+my}]});
    await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x,y}]});
    if (hold) {
      await p.waitForSelector("#swipe-wheel");
      const wheel = await p.locator("#swipe-wheel").boundingBox();
      const {width,height} = p.viewportSize();
      assert.ok(wheel.x >= 0 && wheel.y >= 0 && wheel.x+wheel.width <= width && wheel.y+wheel.height <= height,
        "long-press wheel clipped at "+tile);
    }
    if (dx || dy) await move(dx,dy);
    if (action) {
      await p.waitForSelector('#swipe-tip[data-action="'+action+'"]');
      assert.ok(await p.isVisible('#swipe-wheel .selected[data-swipe="'+action+'"]'));
    }
    if (center) await move(0,0);
    if (panTo) {
      await move(...panTo);
      await p.waitForSelector("#swipe-wheel",{state:"hidden"});
      assert.ok(await p.isHidden("#swipe-tip"));
    }
    await cdp.send("Input.dispatchTouchEvent",{type:cancel ? "touchCancel" : "touchEnd",touchPoints:[]});
    await p.waitForSelector("#swipe-tip",{state:"hidden"});
    assert.ok(await p.isHidden("#swipe-wheel"));
  }
  await slide('.cell.zero[data-i="5050"]',38,0,"chord");
  await p.waitForSelector("#toast");
  await p.click("#map",{position:{x:4,y:4}});
  await p.waitForSelector('.cell[data-i="0"]');
  const tile = '.cell[data-i="404"]';
  await p.locator(tile).scrollIntoViewIfNeeded();
  // A stationary release, returning to the center and an interrupted hold
  // must not open a tile. A deliberate selection can exceed the pan radius.
  await slide('.cell[data-i="0"]',0,0,null,{hold:true});
  await slide(tile,42,0,"chord",{hold:true,cancel:true});
  await slide(tile,0,-42,"flag",{hold:true,center:true});
  await slide(tile,-42,0,"cancel",{hold:true});
  // A short swipe still selects a direction inside the hold wheel's center.
  await slide(tile,0,-18,"flag",{center:true});
  // A phone may report its first move near the rim, past the old 76px pan
  // threshold. It should still be possible to return to the center.
  await slide(tile,0,94,"question",{center:true});
  // Send a flick without waiting for a selector before releasing. Verify
  // that the wheel reaches an actual frame, not just the pointerup handler.
  const origin = await p.locator(tile).boundingBox();
  const x = origin.x+origin.width/2, y = origin.y+origin.height/2;
  await p.evaluate(()=>{
    window.swipeFrames = [];
    function recordFrame() {
      if (!window.swipeFrames) return;
      const wheel = document.getElementById("swipe-wheel");
      if (wheel.offsetWidth) window.swipeFrames.push(wheel.querySelector(".selected")?.dataset.swipe || "center");
      requestAnimationFrame(recordFrame);
    }
    requestAnimationFrame(recordFrame);
  });
  await cdp.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x,y}]});
  await cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:x-6,y}]});
  const immediate = await p.isVisible("#swipe-wheel");
  await cdp.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:x-46,y}]});
  await cdp.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
  assert.ok(immediate,"wheel missing at the start of a touch drag");
  await p.waitForSelector("#swipe-wheel",{state:"hidden"});
  const frames = await p.evaluate(()=>{const painted=window.swipeFrames;delete window.swipeFrames;return painted});
  assert.ok(frames.includes("cancel"),"a quick flick never painted the selected action");
  assert.equal(await p.locator(".cell.open.p1,.cell.mine,.cell.flag,.cell.question").count(),0);
  await slide(tile,0,-105,"flag",{hold:true});
  await p.waitForSelector(tile+".flag");
  assert.equal(await p.locator("#viewport").evaluate(view=>view.scrollTop),0);
  await slide(tile,0,45,"question",{hold:true});
  await p.waitForSelector(tile+".question");
  await slide(tile,0,-36,"flag");
  await p.waitForSelector(tile+".flag");
  await slide(tile,0,36,"question");
  await p.waitForSelector(tile+".question");
  await slide(tile,-40,0,"cancel");
  await slide(tile,0,-36,"flag",{cancel:true});
  assert.ok(await p.isVisible(tile+".question"));
  await slide(tile,0,36,"question");
  await p.waitForSelector(tile+".question",{state:"detached"});
  // A quick swipe can still become a pan after the wheel highlights a mark.
  await slide(tile,0,-36,"flag",{panTo:[0,-110]});
  await p.waitForFunction(()=>document.querySelector("#viewport").scrollTop>0);
  await slide(tile,-110,0);
  await p.waitForFunction(()=>document.querySelector("#viewport").scrollLeft>0);
  assert.equal(await p.locator(".cell.open.p1,.cell.mine,.cell.flag,.cell.question").count(),0);
  await p.click("#map",{position:{x:4,y:4}});
  await p.waitForSelector('.cell[data-i="0"]');
  await p.locator(tile).scrollIntoViewIfNeeded();
  const box = await p.locator(tile).boundingBox();
  await p.mouse.move(box.x+12,box.y+12);
  await p.mouse.down();
  await p.waitForSelector("#swipe-wheel");
  assert.equal(await p.textContent("#swipe-tip"),"Slide to choose");
  assert.equal(await p.locator("#swipe-wheel [data-swipe] svg:visible").count(),4);
  assert.ok(await p.isHidden("#swipe-wheel .selected"));
  await p.mouse.move(box.x+12,box.y-24);
  await p.keyboard.press("Escape");
  await p.waitForSelector("#swipe-wheel",{state:"hidden"});
  await p.mouse.up();
  await p.mouse.move(box.x+12,box.y+12);
  await p.mouse.down();
  await p.mouse.move(box.x+12,box.y-24);
  assert.ok(await p.isVisible('#swipe-wheel .selected[data-swipe="flag"]'));
  await p.mouse.up();
  await p.waitForSelector(tile+".flag");
  await p.focus(tile);
  await p.keyboard.press("f");
  await p.waitForSelector(tile+".question");
  await p.keyboard.press("f");
  await p.waitForSelector(tile+".question",{state:"detached"});
  await p.keyboard.press("2");
  await p.tap(tile);
  await p.waitForSelector(tile+".open");
  await p.waitForSelector("#stun",{state:"hidden"});
  await p.tap("#swipe-mode");
  await p.waitForSelector("#tools");
  // A long-lived tab can wake up to a newer deployment. Never interrupt a
  // round, and let the player load the new assets from the lobby.
  const newer = async route=>{
    const response = await route.fetch();
    await route.fulfill({response,headers:{...response.headers(),"x-mms-client-version":"0".repeat(32)}});
  };
  await p.route("**/api/presence",newer);
  await p.route("**/api/auth/session",newer);
  await p.route("**/api/notifications",newer);
  await p.evaluate(()=>window.dispatchEvent(new Event("online")));
  await p.waitForFunction(()=>!document.getElementById("client-update").hidden);
  assert.ok(await p.isHidden("#client-update") && await p.isVisible("#board"));
  await p.tap("#leave");
  await p.tap("#confirm-submit");
  await p.waitForSelector("#client-update");
  await p.unroute("**/api/presence",newer);
  await p.unroute("**/api/auth/session",newer);
  await p.unroute("**/api/notifications",newer);
  await Promise.all([p.waitForEvent("load"),p.tap("#client-update")]);
  await p.waitForSelector("#online");
  assert.ok(await p.isHidden("#client-update"));
  assert.equal(await p.evaluate(()=>localStorage.getItem("mms:swipe")),"false");
  await boardSteps(p);
  await normalBonusCap(p);
  await p.context().close();
  console.log("PASS saved swipe setting, immediate and held wheels, touch and mouse actions, cancellation, panning and keyboard controls");
}

// Reproduce coalesced snapshots on a spectator's virtual board without
// depending on the random starting frontier or the speed of either player.
async function boardSteps(p) {
  const result = await p.evaluate(async () => {
    const {paintBoard} = await import(performance.getEntriesByType("resource").find(r=>r.name.endsWith("/board.js")).name);
    document.getElementById("lobby").hidden = true;
    document.getElementById("room").hidden = document.getElementById("arena").hidden = false;
    const human = {id:"p1",avatar:{fur:"tortie",glasses:"shades"}}, bot = {id:"p2",bot:true};
    const state = {width:100,height:100,level:"mega",roomId:"TEST",round:1,seq:1,marks:[],mineCount:1000,safeTotal:9000,
      revealed:[{x:50,y:50,value:0,openedBy:"start"}],revealedSafe:1,players:[human,bot]};
    const paint = changes => paintBoard({...state,...changes},false,null,"p3");
    paint({});
    const count = () => document.querySelectorAll(".board-step").length;
    const initial = count();
    const players = [{...human,lastOpen:{seq:3,index:5050}},{...bot,lastOpen:{seq:5,index:5053}}];
    const cells = [51,52,53].map(x=>({x,y:50,value:1,openedBy:x===53 ? "p2" : "p1"}));
    paint({players,seq:6,delta:true,revealed:cells,revealedSafe:4});
    const nodes = [...document.querySelectorAll(".board-step")];
    const sprites = nodes.map(n=>[n.dataset.i,n.dataset.seat,n.querySelector("canvas").dataset.character ||
      n.querySelector("canvas").dataset.fur,getComputedStyle(n).pointerEvents]);
    const visible = nodes.every(n=>n.querySelector("canvas").getAnimations().some(a=>a.animationName==="step-hop"));
    paint({players,seq:7,revealed:[...state.revealed,...cells,{x:54,y:50,value:1,openedBy:"auto"}],revealedSafe:5});
    const preserved = count() === 2 && nodes.every(n=>n.isConnected);
    paint({players:[players[0],{...players[1],mineHits:1}],seq:8,delta:true,revealed:[],revealedSafe:5});
    return {initial,sprites,visible,preserved,afterHit:[...document.querySelectorAll(".board-step")].map(n=>n.dataset.seat)};
  });
  assert.deepEqual(result,{initial:0,visible:true,preserved:true,afterHit:["p1"],
    sprites:[["5050","p1","tortie","none"],["5053","p2","robot-cat","none"]]});
  await p.waitForSelector(".board-step",{state:"detached"});
  console.log("PASS virtual board spectator, chord and robot steps, no replay after automatic reveals or opponent hits");
}

// The isolated board tab has no live socket. Advance only the renderer's
// elapsed time from an in-progress snapshot, including a nonzero combo.
async function normalBonusCap(p) {
  const samples = await p.evaluate(async ()=>{
    const {render,setConnection} = await import(performance.getEntriesByType("resource").find(r=>r.name.endsWith("/game.js")).name);
    const player = {id:"p1",name:"Cat",avatar:{},connected:true,score:10,combo:3,openedSafe:1};
    const now = performance.now();
    let elapsed = 0;
    performance.now = () => now+elapsed;
    try {
      render({roomId:"BONUS",round:1,seq:1,mode:"quick",gameMode:"normal",phase:"playing",capacity:2,
        width:8,height:8,level:"easy",mineCount:10,safeTotal:54,revealedSafe:1,events:[],marks:[],
        revealed:[{x:4,y:4,value:1,openedBy:"p1"}],players:[player,{...player,id:"p2",name:"Dog"}],
        scoreRate:.5,scoreLimit:4,scorePool:1.5,elapsedMs:3000,idleMs:0,actionPoints:10,cellBonus:1},"p1");
      return [0,2000,5000,18000].map(ms=>{
        elapsed = ms;
        setConnection("연결됨",true);
        return [document.getElementById("pool").textContent,document.getElementById("bonus-info").textContent];
      });
    } finally {
      delete performance.now;
    }
  });
  assert.deepEqual(samples,[
    ["1.5","One safe tile +15.5 pts"],
    ["2.5","One safe tile +16.5 pts"],
    ["4.0","One safe tile +18.0 pts"],
    ["4.0","One safe tile +18.0 pts"]
  ]);
  assert.equal(await p.textContent("#multiplier"),"Combo ×1.3");
  // Changing the last digit must not wrap the combo and shift the board.
  for (const [width,height] of [[320,568],[660,370],[850,680]]) {
    await p.setViewportSize({width,height});
    assert.ok(await p.locator("#pool-panel").evaluate(panel=>{
      const pool = panel.querySelector("#pool");
      const heights = new Set();
      for (let i=0;i<=40;i++) {
        pool.textContent = (i/10).toFixed(1);
        heights.add(panel.offsetHeight);
      }
      return heights.size === 1 && panel.offsetHeight > 0;
    }),"Time bonus layout changed at width "+width);
  }
  console.log("PASS Normal raw bonus, separate combo and eight-second cap");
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
  await remote.tap("#customize");
  await remote.waitForSelector('.slot [data-fur="tortie"][data-right="fish"]');
  await catDialogFits(remote,"#customizer");
  await audit(remote,"English mobile wardrobe");
  await remote.tap(".slot:first-of-type .slot-delete");
  assert.equal(await remote.locator(".slot canvas").count(),0);
  await remote.tap("#cat-undo");
  assert.equal(await remote.locator(".slot canvas").count(),1);
  await remote.keyboard.press("Escape");
  await remote.tap("#record");
  await remote.waitForSelector("#average-score");
  await audit(remote,"English score breakdown");
  await remote.tap('[data-group="byLevel"]');
  assert.match(await remote.textContent('#score-rows [data-category="normal"] th'),/Intermediate/);
  await remote.tap('[data-group="byRoomType"]');
  assert.match(await remote.textContent('#score-rows [data-category="create"] th'),/^Private match/);
  assert.match(await remote.textContent('#score-rows [data-category="quick"] th'),/^Public match/);
  await remote.tap('[aria-controls="recent"]');
  await remote.waitForSelector("#history li");
  assert.equal(await remote.textContent("#history .match-coins"),"1st · +6 coins");
  await audit(remote,"English match history");
  // The same member should see the separate history in a new session.
  await remote.setViewportSize({width:320,height:740});
  await remote.tap("#stats-ai");
  assert.equal(await remote.locator("#history li").count(),1);
  assert.equal(await remote.textContent("#history .match-ai"),"2 AI players · Lv.10");
  await fits(remote);
  await audit(remote,"English mobile AI history");
  await remote.tap('[aria-controls="overview"]');
  assert.equal(await remote.textContent("#total-games"),"1");
  assert.ok(await remote.isVisible('[data-group="byBotLevel"]'));
  await fits(remote);
  await audit(remote,"English mobile AI stats");
  await remote.keyboard.press("Escape");
  await remote.setViewportSize({width:390,height:844});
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

async function logoutInAnotherTab(p) {
  await p.click("#account");
  await p.waitForSelector("#profile");
  await p.click("#account-tab");
  await p.waitForSelector("#account-id");
  assert.ok(await p.inputValue("#account-id"));
  const tab = await p.context().newPage();
  const editor = await p.context().newPage();
  editor.setDefaultTimeout(8000);
  let release;
  const gate = new Promise(resolve => { release = resolve; });
  try {
    // Delay a save response until after logout has closed both dialogs.
    await editor.goto(p.url());
    await editor.click("#customize");
    await editor.waitForSelector("#cat-preview canvas");
    await editor.route("**/api/auth/avatar", async route => {
      await gate;
      await route.fulfill({json:{ok:true}});
    });
    await Promise.all([editor.waitForRequest("**/api/auth/avatar"), editor.click("#cat-save")]);
    await tab.goto(p.url());
    await tab.click("#account");
    await tab.waitForSelector("#profile");
    await tab.click("#logout");
    await tab.waitForSelector("#profile",{state:"hidden"});
    await p.bringToFront();
    await p.waitForSelector("#profile",{state:"hidden"});
    await p.waitForFunction(()=>document.getElementById("account-label").textContent==="로그인");
    assert.equal(await p.inputValue("#account-id"),"");
    assert.equal(await p.evaluate(()=>sessionStorage.getItem("mms:room")),null);
    await editor.waitForSelector("#customizer",{state:"hidden"});
    release();
    await editor.waitForFunction(()=>!document.getElementById("cat-form").inert);
    assert.equal(await editor.locator("#cat-preview canvas").count(),0);
    assert.equal(await editor.textContent("#cat-look"),"");
  } finally {
    release();
    await editor.close();
    await tab.close();
  }
  console.log("PASS signing out clears other tabs even when a wardrobe save is in flight");
}

async function accounts(p,browser,secondBase) {
  await aiHistory(p);
  await p.click("#record");
  await p.waitForSelector("#profile");
  await audit(p,"score breakdown");
  assert.equal(await p.textContent("#total-games"),"2");
  assert.equal(await p.textContent("#average-score"),"0.0");
  assert.equal(await p.textContent("#lowest-score"),"0.0");
  assert.equal(await p.textContent("#total-score"),"0.0");
  assert.ok(await p.isHidden("#score-coverage"));
  assert.ok(await p.isVisible("#average-duration"));
  for (const [group,key] of [["byGameMode","normal"],["byCapacity","2"],["byLevel","normal"],["byRoomType","create"],["byOutcome","loss"],["bySetup","normal/2/normal"]]) {
    await p.click('[data-group="'+group+'"]');
    const row=p.locator('#score-rows [data-category="'+key+'"]');
    assert.equal(await row.locator("small").textContent(),group==="byOutcome"?"1경기":"2경기");
    assert.equal(await row.locator(".mean").textContent(),"0.0");
  }
  await p.click('[aria-controls="recent"]');
  await audit(p,"match history");
  assert.equal(await p.locator("#history li").count(),2);
  assert.deepEqual(await p.locator("#history .match-coins").allTextContents(),["1위 · +6코인"]);
  assert.equal(await p.locator("#score-trend button").count(),2);
  await p.click("#score-trend button:first-child");
  assert.ok(await p.isVisible("#history li:last-child.selected"));
  assert.ok(await p.isHidden("#empty-history"));
  assert.deepEqual(await p.locator("#summary b").allTextContents(),["1","1","0","50%"]);
  await p.click("#account-tab");
  await p.click("#change-password");
  await audit(p,"password change");
  await p.fill("#current-password","mms-temp-password");
  await p.fill("#new-password","a new password");
  await p.fill("#confirm-password","a new password");
  await p.click("#manage-submit");
  await p.waitForSelector("#manage",{state:"hidden"});
  await login(p,false,"a new password");
  await logoutInAnotherTab(p);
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
  await p.click("#find");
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

async function acceptAI(p, level, locked = false) {
  await p.click("#start-ai");
  await p.waitForSelector("#confirm #ai-level");
  assert.equal(await p.isDisabled("#ai-level"),locked);
  assert.equal(await p.isDisabled("#ai-auto"),locked);
  assert.equal(await p.isVisible("#ai-locked"),locked);
  if (!locked && level) await p.fill("#ai-level",String(level));
  assert.equal(await p.getAttribute("#ai-auto","aria-pressed"),String(!level));
  if (level) assert.equal(await p.inputValue("#ai-level"),String(level));
  await p.click("#confirm-submit");
}

function setVisible(p,visible) {
  return p.evaluate(value=>{
    Object.defineProperty(document,"hidden",{configurable:true,value:!value});
    document.dispatchEvent(new Event("visibilitychange"));
  },visible);
}

async function idleResults(browser,base) {
  for (const practice of [true,false]) {
    const p = await open(browser,base,true,"en-US");
    await p.clock.install();
    const joins = [], actions = [], replies = [];
    await p.routeWebSocket("**/ws",socket=>{
      const frames = [];
      replies.push(frames);
      // Drop the first restart before it reaches the server.
      const dropped = practice && replies.length === 2;
      const server = dropped ? null : socket.connectToServer();
      socket.onMessage(data=>{
        const v = JSON.parse(data);
        if (v.type === "join") {
          joins.push([v.mode,!!v.resultSeq,v.resultAction]);
          // Exercise the fallback on servers that ignore the new field.
          if (!practice) delete v.resultAction;
        } else actions.push(v.type);
        if (dropped) return socket.close({code:1001,reason:"Network change"});
        server.send(JSON.stringify(v));
      });
      server?.onMessage(data=>{
        const v = JSON.parse(data);
        frames.push(v.state?.phase || v.type);
        socket.send(data);
      });
    });
    const idle = async ()=>{
      await p.clock.fastForward(121000);
      assert.equal(await p.textContent("#connection"),"Viewing results");
      assert.ok(await p.evaluate(()=>Number(sessionStorage.getItem("mms:resultSeq")) > 0));
    };
    if (practice) {
      await p.click("#practice");
      await p.click("#start");
    } else {
      await queue(p,"normal",2,"easy");
      await acceptAI(p,1);
    }
    await p.waitForSelector("#resign");
    await resign(p);
    await p.waitForSelector("#result");
    const prior = await p.textContent("#result-message");
    await p.clock.fastForward(105000);
    await p.keyboard.press("Shift");
    await p.clock.fastForward(40000);
    assert.ok(await p.isVisible("#connection.online"),"ignored activity while reading the score");
    await idle();
    assert.equal(await p.textContent("#result-message"),prior);
    if (practice) {
      await p.locator("#rematch").evaluate(button=>{for (let i=0;i<6;i++) button.click();});
      await p.waitForSelector("#resign");
      assert.deepEqual(joins.slice(1),[["resume",true,"ready"],["resume",true,"ready"]]);
      assert.deepEqual(replies.at(-1),["welcome","playing"]);
      assert.ok(!actions.includes("ready"));
      await resign(p);
      await p.waitForSelector("#result");
      await idle();
      await p.click("#back");
      await p.waitForSelector("#lobby");
      assert.deepEqual(joins.at(-1),["resume",true,"leave"]);
      assert.deepEqual(replies.at(-1),["left"]);
    } else {
      if (await p.isHidden("#chat-input")) await p.click("#chat-toggle");
      await p.fill("#chat-input","Still here");
      await p.press("#chat-input","Enter");
      await p.locator("#chat-log").getByText("Still here",{exact:true}).waitFor();
      assert.equal(actions.filter(type=>type==="chat").length,1);
      await idle();
      await p.click("#return-waiting");
      await p.waitForSelector("#ready");
      assert.deepEqual(joins.at(-1),["resume",true,"returnWaiting"]);
      assert.equal(actions.filter(type=>type==="returnWaiting").length,1);
      await p.click("#leave");
      await p.waitForSelector("#lobby");
    }
    await p.context().close();
  }
  console.log("PASS visible idle results, guarded restart retry, first chat, older server return and direct exit");
}

async function idlePractice(browser,base,secondBase) {
  const p = await open(browser,base,true,"en-US");
  await p.clock.install();
  const joins = [], actions = [], frames = [];
  await p.routeWebSocket("**/ws",socket=>{
    const drop = joins.length === 1;
    const server = drop ? null : socket.connectToServer();
    socket.onMessage(data=>{
      const v = JSON.parse(data);
      if (v.type === "join") joins.push([v.mode,v.practiceVersion]);
      else actions.push(v.type);
      if (drop) return socket.close({code:1001,reason:"Interrupted connection"});
      server.send(data);
    });
    server?.onMessage(data=>{
      const v = JSON.parse(data);
      if (v.state) frames.push(v.state);
      socket.send(data);
    });
  });
  const idle = async page=>{
    await page.clock.fastForward(301000);
    assert.equal(await page.textContent("#connection"),"Connects on input");
    assert.ok(!await page.locator("#arena").evaluate(el=>el.inert));
    return page.evaluate(()=>Number(sessionStorage.getItem("mms:practiceVersion")));
  };
  await p.click("#practice");
  await p.check("#levels input[value=expert]");
  await p.click("#start");
  await p.waitForSelector("#resign");
  const before = frames[0];
  await p.clock.fastForward(240000);
  await p.keyboard.press("Shift");
  await p.clock.fastForward(90000);
  assert.ok(await p.isVisible("#connection.online"),"practice activity was ignored");
  await p.click("#zoom");
  const target = p.locator(".cell:not(.open)").last();
  const id = await target.getAttribute("data-i");
  await target.focus();
  const position = () => p.evaluate(()=>{
    const v = document.getElementById("viewport");
    return [v.scrollLeft,v.scrollTop,document.getElementById("zoom-level").textContent,document.activeElement?.dataset.i];
  });
  assert.equal(await idle(p),before.practiceVersion);
  await fits(p);
  await audit(p,"idle practice");
  const where = await position();
  await p.keyboard.press("f");
  await p.waitForSelector(".cell.flag");
  assert.deepEqual(joins.slice(1),[["resume",before.practiceVersion],["resume",before.practiceVersion]]);
  assert.deepEqual(actions,["mark"]);
  assert.equal(await p.getAttribute(".cell.flag","data-i"),id);
  assert.deepEqual(await position(),where,"resume lost keyboard focus, pan or zoom");
  assert.equal(frames.at(-1).round,before.round);
  assert.equal(await idle(p),frames.at(-1).practiceVersion);
  await p.tap("[data-tool=question]");
  await p.tap(".cell.flag");
  await p.waitForSelector(".cell.question");
  assert.deepEqual(actions,["mark","mark"]);
  await idle(p);
  await resign(p);
  await p.waitForSelector("#result");
  assert.deepEqual(actions,["mark","mark","resign"]);
  await p.click("#rematch");
  await p.waitForSelector("#resign");
  await idle(p);
  await p.click("#leave");
  await p.click("#confirm-submit");
  await p.waitForSelector("#lobby");
  assert.deepEqual(actions,["mark","mark","resign","ready","leave"]);
  await p.context().close();

  const old = await open(browser,base,false,"en-US");
  await old.clock.install();
  const sent = [];
  old.on("websocket",ws=>ws.on("framesent",({payload})=>sent.push(JSON.parse(payload).type)));
  await old.click("#practice");
  await old.click("#start");
  await old.waitForSelector("#resign");
  const code = await old.evaluate(()=>sessionStorage.getItem("mms:room"));
  assert.ok(await idle(old));
  const other = await old.context().newPage();
  await other.addInitScript(room=>sessionStorage.setItem("mms:room",room),code);
  await other.goto(secondBase);
  await other.waitForSelector("#resign",{timeout:8000});
  await old.locator(".cell:not(.open)").first().click({button:"right"});
  await old.waitForSelector("#lobby");
  assert.deepEqual(sent,["join","join"]);
  assert.equal(await other.locator(".cell.flag").count(),0);
  await other.locator(".cell:not(.open)").first().click({button:"right"});
  await other.waitForSelector(".cell.flag",{timeout:8000});
  await other.click("#leave");
  await other.click("#confirm-submit");
  await other.waitForSelector("#lobby");
  await old.context().close();
  console.log("PASS visible practice input, retry, activity, exit and newer tab");
}

// Advance only the page clock. The server still validates an ordinary live
// session. This tests renewal scheduling, not the storage expiration policy.
async function idleRoomRenewal(browser,base) {
  const p = await open(browser,base,true,"en-US");
  await p.clock.install();
  const sockets = [], joins = [], actions = [];
  let last;
  p.on("websocket",socket=>{
    sockets.push(socket);
    socket.on("framereceived",({payload})=>{
      const {state} = JSON.parse(payload);
      if (state) last = state;
    });
    socket.on("framesent",({payload})=>{
      const message = JSON.parse(payload);
      if (message.type === "join") joins.push(message);
      else actions.push(message.type);
    });
  });
  await p.click("#practice");
  await p.click("#start");
  await p.waitForSelector("#resign");
  await p.locator(".cell:not(.open)").first().click({button:"right"});
  await p.waitForSelector(".cell.flag");
  for (const ended of [false,true]) {
    if (ended) {
      await resign(p);
      await p.waitForSelector("#result");
    }
    for (const hidden of [false,true]) {
      const before = last, count = sockets.length, sent = actions.length;
      const closed = sockets.at(-1).waitForEvent("close",{timeout:8000});
      if (hidden) await setVisible(p,false);
      await p.clock.fastForward(hidden ? 61000 : ended ? 121000 : 301000);
      await closed;
      await p.clock.fastForward(12*60*60*1000-30000);
      assert.equal(sockets.length,count,"renewed too early");
      await p.clock.fastForward(32000);
      if (hidden) {
        assert.equal(sockets.length,count,"renewed a hidden tab");
        await setVisible(p,true);
      }
      await p.waitForSelector("#connection.online",{timeout:10000});
      assert.equal(sockets.length,count+1);
      assert.equal(joins.at(-1).mode,"resume");
      if (ended) assert.equal(joins.at(-1).resultSeq,before.seq);
      else assert.equal(joins.at(-1).practiceVersion,before.practiceVersion);
      assert.equal(last.roomId,before.roomId);
      assert.equal(last.round,before.round);
      assert.equal(last.phase,before.phase);
      assert.deepEqual(last.marks,before.marks);
      assert.equal(actions.length,sent,"renewal replayed an input");
    }
  }
  await p.click("#back");
  await p.waitForSelector("#lobby");
  await p.context().close();
  console.log("PASS 12-hour visible renewal and hidden pause for practice and results");
}

async function hiddenPractice(browser,base,secondBase) {
  const p = await open(browser,base,false);
  await p.clock.install();
  const sockets = [], states = [];
  p.on("websocket",ws=>{
    sockets.push(ws);
    ws.on("framereceived",({payload})=>{
      const {state} = JSON.parse(payload);
      if (state) states.push(state);
    });
  });
  await p.click("#practice");
  await p.click("#start");
  await p.waitForSelector("#resign");
  await p.locator(".cell:not(.open)").first().click({button:"right"});
  await p.waitForSelector(".cell.flag");
  const before = states.at(-1), opened = await p.locator(".cell.open").count();
  const events = await p.textContent("#events");
  assert.ok(before.practiceVersion > 0);
  await p.clock.fastForward(180000);
  assert.ok(!sockets[0].isClosed(),"visible practice disconnected");
  await setVisible(p,false);
  await p.clock.fastForward(50000);
  await setVisible(p,true);
  await p.clock.fastForward(20000);
  assert.ok(!sockets[0].isClosed(),"short absence closed practice");
  const pause = async freeze=>{
    const closed = sockets.at(-1).waitForEvent("close",{timeout:8000});
    await setVisible(p,false);
    if (freeze) await p.evaluate(()=>document.dispatchEvent(new Event("freeze")));
    else await p.clock.fastForward(61000);
    await closed;
    assert.equal(await p.evaluate(()=>Number(sessionStorage.getItem("mms:practiceVersion"))),states.at(-1).practiceVersion);
  };
  await pause(false);
  await p.addInitScript(()=>Object.defineProperty(document,"hidden",{configurable:true,value:true}));
  await p.reload();
  await p.waitForSelector("#room");
  await p.clock.fastForward(120000);
  assert.equal(sockets.length,1,"hidden reload resumed practice");
  await setVisible(p,true);
  await p.waitForSelector(".cell.flag");
  const resumed = states.at(-1);
  assert.equal(sockets.length,2);
  assert.ok(resumed.practiceVersion > before.practiceVersion && !resumed.delta);
  assert.equal(resumed.round,before.round);
  assert.deepEqual(resumed.events,states[0].events);
  assert.equal(await p.textContent("#events"),events);
  assert.deepEqual(resumed.marks,before.marks);
  assert.equal(await p.locator(".cell.open").count(),opened);
  await pause(true);
  const other = await p.context().newPage();
  await other.addInitScript(room=>sessionStorage.setItem("mms:room",room),before.roomId);
  await other.goto(secondBase);
  await other.waitForSelector(".cell.flag",{timeout:8000});
  await setVisible(p,true);
  await p.waitForSelector("#lobby");
  assert.equal(await p.evaluate(()=>sessionStorage.getItem("mms:practiceVersion")),null);
  await resign(other);
  await other.click("#back");
  await other.waitForSelector("#lobby",{timeout:8000});
  await p.context().close();
  console.log("PASS hidden practice, foreground play, reload, freeze and newer tab ownership");
}

async function hiddenResults(browser,base) {
  const p = await open(browser,base,true);
  const sockets = [];
  p.on("websocket",ws=>sockets.push(ws));
  await p.evaluate(()=>{
    window.WebSocket = class extends WebSocket {
      constructor(...args) {
        super(...args);
        window.gameConnection = this;
      }
    };
  });
  await p.clock.install();
  const result = ()=>p.evaluate(()=>["invite-code","result-title","result-message","events","clock"]
    .map(id=>document.getElementById(id).textContent));
  const pause = async ()=>{
    const ws = sockets.at(-1);
    const closed = ws.waitForEvent("close",{timeout:8000});
    await setVisible(p,false);
    await p.clock.fastForward(61000);
    await closed;
    assert.ok(await p.evaluate(()=>Number(sessionStorage.getItem("mms:resultSeq")) > 0));
    const count = sockets.length;
    await p.clock.fastForward(120000);
    assert.equal(sockets.length,count,"reconnected while the result was hidden");
  };
  for (const mode of ["practice","quick"]) {
    if (mode==="practice") {
      await p.click("#practice");
      await p.click("#start");
    } else {
      await queue(p,"normal",2,"easy");
      await setVisible(p,false);
      await p.clock.fastForward(65000);
      assert.ok(!sockets.at(-1).isClosed(),"closed the waiting room");
      await setVisible(p,true);
      await acceptAI(p,1);
    }
    await p.waitForSelector("#resign");
    if (mode==="quick") {
      await setVisible(p,false);
      await p.clock.fastForward(65000);
      assert.ok(!sockets.at(-1).isClosed(),"closed a running AI game");
      await setVisible(p,true);
    }
    await resign(p);
    await p.waitForSelector("#result");
    const prior = await result();
    const count = sockets.length;
    await setVisible(p,false);
    await p.clock.fastForward(55000);
    await setVisible(p,true);
    await p.clock.fastForward(10000);
    assert.ok(!sockets.at(-1).isClosed() && sockets.length===count,"short visit replaced a socket");
    await pause();
    await setVisible(p,true);
    await p.waitForSelector("#connection.online");
    assert.equal(sockets.length,count+1);
    assert.deepEqual(await result(),prior);
    assert.equal(await p.evaluate(()=>sessionStorage.getItem("mms:resultSeq")),null);
    if (mode==="practice") {
      // Lose the socket before the one-minute timer and let the browser
      // reload this background tab. Neither event should reopen the seat.
      await setVisible(p,false);
      await Promise.all([
        sockets.at(-1).waitForEvent("close",{timeout:8000}),
        p.evaluate(()=>window.gameConnection.close())
      ]);
      await p.clock.fastForward(10000);
      assert.ok(await p.evaluate(()=>Number(sessionStorage.getItem("mms:resultSeq")) > 0));
      await p.addInitScript(()=>Object.defineProperty(document,"hidden",{configurable:true,value:true}));
      await p.reload();
      await p.waitForSelector("#room");
      await p.clock.fastForward(10000);
      assert.equal(sockets.length,count+1,"hidden result reconnected after loss or reload");
      await setVisible(p,true);
      await p.waitForSelector("#connection.online");
      assert.equal(sockets.length,count+2);
      assert.deepEqual(await result(),prior);
      await p.click("#rematch");
      await p.waitForSelector("#resign");
      await resign(p);
      await p.waitForSelector("#result");
      await pause();
      // Another tab takes the seat before the old result becomes visible.
      const other = await p.context().newPage();
      await other.addInitScript(room=>sessionStorage.setItem("mms:room",room),prior[0]);
      await other.goto(base);
      await other.click("#rematch",{timeout:8000});
      await other.waitForSelector("#resign",{timeout:8000});
      await setVisible(p,true);
      await p.waitForSelector("#lobby");
      await resign(other);
      await other.click("#back");
      await other.waitForSelector("#lobby",{timeout:8000});
      await other.close();
    } else {
      await p.click("#return-waiting");
      await p.waitForSelector("#ready");
      await p.click("#leave");
      await p.waitForSelector("#lobby");
    }
  }
  await p.context().close();
  console.log("PASS hidden solo results, live waiting and play, rematch and newer tab ownership");
}

async function aiHistory(p) {
  const profile = async () => (await p.request.get(new URL("/api/profile",p.url()).href)).json();
  const before = await profile();
  assert.equal(before.scores.games,2);
  assert.equal(before.coins,16);
  assert.ok(!before.ai);
  await p.click("#record");
  await p.click("#stats-ai");
  assert.ok(await p.isVisible("#empty-history"));
  assert.match(await p.textContent("#empty-history"),/AI/);
  assert.equal(await p.textContent("#total-games"),"0");
  assert.ok(await p.isHidden("#history"));
  await audit(p,"empty AI history");
  await p.keyboard.press("Escape");

  await queue(p,"normal",3,"hard");
  await acceptAI(p,10);
  await p.waitForSelector("#resign");
  await resign(p);
  await p.waitForSelector("#result-title.loss");
  assert.ok(await p.isHidden("#result-coins"));
  assert.match(await p.textContent("#result-streak"),/AI 대전/);
  await p.click("#back");
  await p.waitForSelector("#lobby");
  const {ai,...human} = await profile();
  assert.deepEqual(human,before,"AI result changed human scores, streak, rewards or recent matches");
  assert.equal(ai.scores.games,1);
  assert.equal(ai.byBotLevel["10"].losses,1);
  assert.equal(ai.byRoomType.quick.games,1);
  assert.equal(ai.bySetup["normal/3/hard"].games,1);
  assert.equal(ai.recent.length,1);
  assert.equal(ai.recent[0].botCount,2);
  assert.equal(ai.recent[0].botLevel,10);
  assert.equal(ai.recent[0].reason,"resign");
  await p.click("#record");
  await p.click("#stats-ai");
  assert.equal(await p.getAttribute("#stats-ai","aria-pressed"),"true");
  assert.ok(await p.isVisible("#ai-stats-note"));
  assert.equal(await p.textContent("#total-games"),"1");
  assert.deepEqual(await p.locator("#summary b").allTextContents(),["0","1","0","0%"]);
  assert.equal(await p.getAttribute('[data-group="byBotLevel"]',"aria-pressed"),"true");
  assert.equal(await p.textContent('#score-rows [data-category="10"] small'),"1경기");
  assert.equal(await p.locator("#overview .reward-progress").count(),0);
  assert.ok(await p.isHidden("#quick-streak"));
  await audit(p,"AI stats by difficulty");
  await p.click('[aria-controls="recent"]');
  assert.equal(await p.textContent("#history .match-ai"),"AI 2명 · Lv.10");
  assert.equal(await p.locator("#score-trend button").count(),1);
  await p.click("#stats-human");
  assert.equal(await p.getAttribute("#stats-human","aria-pressed"),"true");
  assert.equal(await p.locator("#history li").count(),2);
  assert.equal(await p.locator("#history .match-ai").count(),0);
  await p.keyboard.press("Escape");
  console.log("PASS signed-in AI result, difficulty breakdown, isolated history and unchanged human stats");
}

async function aiMatches(a,b) {
  async function checkRobots(p, count, level) {
    const robot = 'canvas.avatar[data-character="robot-cat"]';
    await p.waitForSelector("#players .score.bot " + robot);
    assert.equal(await p.locator("#players .score.bot").count(),count);
    assert.equal(await p.locator('#players .score.bot[data-level="'+level+'"]').count(),count);
    assert.equal(await p.locator("#players .score.bot " + robot).count(),count);
    assert.equal(await p.locator("#players .score:not(.bot) " + robot).count(),0);
    await checkCatIdle(p,"#players .score canvas.avatar",true);
  }

  await queue(b,"normal",2,"hard");
  await b.click("#start-ai");
  await b.waitForSelector("#confirm");
  const slider = b.getByRole("slider",{name:"AI 난이도"});
  assert.deepEqual(await slider.evaluate(el=>[el.type,el.min,el.max,el.step]),["range","1","10","1"]);
  assert.equal(await b.getAttribute("#ai-auto","aria-pressed"),"true");
  await b.locator("#confirm").evaluate(el=>Promise.allSettled(el.getAnimations().map(a=>a.finished)));
  const tick = await b.locator("#ai-ticks span").nth(1).boundingBox();
  await b.touchscreen.tap(tick.x+tick.width/2,tick.y+tick.height/2);
  assert.equal(await b.textContent("#ai-choice"),"2단계 · 초급","tapping the default stop stayed on Auto");
  await slider.press("Home");
  assert.equal(await slider.inputValue(),"1");
  await slider.press("ArrowRight");
  assert.equal(await slider.inputValue(),"2");
  // Drag on the track, then read live pace and error data before releasing.
  const rail = await slider.boundingBox();
  const touch = await b.context().newCDPSession(b);
  await touch.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x:tick.x+tick.width/2,y:rail.y+18}]});
  for (const [n,seconds,chance] of [[6,1.8,1],[7,1.3,0],[8,.9,0],[9,.55,0],[10,.28,0]]) {
    const stop = await b.locator("#ai-ticks span").nth(n-1).boundingBox();
    await touch.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:stop.x+stop.width/2,y:rail.y+18}]});
    await b.waitForFunction(n=>document.getElementById("ai-level").valueAsNumber===n,n);
    const description = await b.textContent("#ai-help");
    assert.ok(description.includes(seconds+"초") && description.includes(chance+"%"),description);
  }
  await touch.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
  await touch.detach();
  assert.match(await b.textContent("#ai-help"),/추측/);
  assert.equal(await slider.getAttribute("aria-valuetext"),"10단계 · 극한");
  assert.equal(await b.textContent("#ai-choice"),"10단계 · 극한");
  await b.tap("#ai-auto");
  assert.equal(await b.getAttribute("#ai-auto","aria-pressed"),"true");
  assert.equal(await b.locator("#ai-ticks .selected").count(),0);
  await b.tap("#ai-auto");
  assert.equal(await b.textContent("#ai-choice"),"10단계 · 극한");
  await audit(b,"AI match confirmation");
  await b.keyboard.press("Escape");
  await b.waitForSelector("#confirm",{state:"hidden"});
  assert.ok(await b.isVisible("#waiting"));
  assert.equal(await b.locator("#seats .win, #seats .bot-ready").count(),0);
  await acceptAI(b,4);
  await b.waitForSelector("#countdown");
  await b.waitForSelector('#seats [data-character="robot-cat"]');
  await b.tap("#ready");
  await b.waitForSelector("#countdown",{state:"hidden"});
  await b.waitForSelector("#start-ai:enabled");
  assert.equal(await b.locator('#seats [data-character="robot-cat"]').count(),0);
  await acceptAI(b,0);
  await checkRobots(b,1,2);
  assert.ok(await b.evaluate(async () => {
    const {playerAvatar} = await import(performance.getEntriesByType("resource").find(r=>r.name.endsWith("/avatar.js")).name);
    const human = playerAvatar({id:"p2", name:"AI 1", avatar:{bot:true,fur:"robot",decoration:"robot"}});
    const bot = document.querySelector("#players .score.bot canvas");
    return human.dataset.decoration === "robot" && !human.dataset.character &&
      human.toDataURL() !== bot.toDataURL() && bot.toDataURL() === playerAvatar({id:"p2",bot:true}).toDataURL();
  }),"only the AI seat should receive the robot cat");
  await b.reload();
  await checkRobots(b,1,2);
  await audit(b,"playing with AI");
  // A random opening may have no playable frontier. Deterministic boards
  // in the game tests exercise when a bot can make its first move.
  await resign(b);
  await b.waitForSelector("#result-title.loss");
  assert.match(await b.textContent("#result-streak"),/게스트/);
  await returnToWaiting(b);
  assert.equal(await b.locator("#seats .absent").count(),1);
  await changeSettings(b,"hardcore",3,"expert");
  await acceptAI(b,4);
  await checkRobots(b,2,4);
  assert.ok(await b.isVisible("#idle"));
  assert.equal(await b.textContent("#map-size"),"16 × 30");
  assert.equal(await b.locator(".cell").count(),16*30);
  await b.click("#leave");
  await b.waitForSelector("#confirm-submit");
  assert.ok(await b.isHidden("#ai-level"),"AI level picker appeared in leave confirmation");
  await b.click("#confirm-submit");
  await b.waitForSelector("#lobby");

  await a.click("#private");
  await a.click("#create");
  await a.check('#party input[value="4"]');
  await a.check('#rules input[value="normal"]');
  await a.check('#levels input[value="hard"]');
  await a.click("#start");
  await a.waitForSelector("#start-ai");
  await a.click("#start-ai");
  await a.waitForSelector("#confirm");
  await b.click("#private");
  await b.waitForSelector("#private-login-hint");
  await verify(b,"invited");
  await matchChoices(b,false);
  await audit(b,"mobile private match choices");
  await b.click("#join");
  await b.fill("#code",await a.textContent("#invite-code"));
  await b.click("#join-form .primary");
  await a.waitForSelector("#seats .p2:not(.absent)");
  await a.waitForSelector("#confirm",{state:"hidden"});
  await acceptAI(a,0);
  await b.waitForSelector("#seats .bot-ready");
  await a.waitForSelector("#waiting-prompt.ai-vote");
  await b.waitForSelector("#waiting-prompt.ai-vote");
  assert.equal(await b.textContent("#waiting-title"),"AI 자동 · 동의 1/2명");
  assert.match(await a.textContent("#waiting-text"),/준비 취소/);
  await audit(b,"AI consent in a group");
  await fits(b);
  const phone = b.viewportSize();
  await b.setViewportSize({width:320,height:480});
  assert.ok(await b.locator("#waiting-prompt").evaluate(el=>{
    const title = el.getBoundingClientRect(), actions = document.querySelector("#waiting .actions").getBoundingClientRect();
    return title.top >= 0 && title.bottom < actions.top && actions.bottom <= innerHeight;
  }),"AI proposal and controls should be visible together");
  await b.tap("#start-ai");
  await b.waitForSelector("#ai-locked");
  assert.ok(await b.isDisabled("#ai-level") && await b.isDisabled("#ai-auto"));
  assert.equal(await b.getAttribute("#ai-auto","aria-pressed"),"true");
  assert.ok(await b.locator("#confirm").evaluate(el=>el.scrollHeight <= el.clientHeight+1),
    "AI consent buttons clipped on a small phone");
  await b.keyboard.press("Escape");
  await b.setViewportSize(phone);
  await b.click("#ready");
  await b.waitForSelector("#seats .p2 .win");
  assert.ok(await b.isVisible("#waiting"),"ordinary ready counted as AI consent");
  await a.click("#ready");
  await b.waitForSelector("#seats .bot-ready",{state:"hidden"});
  assert.equal(await b.locator("#waiting-prompt.ai-vote").count(),0);
  await acceptAI(a,10);
  await b.waitForSelector("#seats .bot-ready");
  assert.equal(await b.textContent("#waiting-title"),"AI 10단계 · 동의 1/2명");
  await acceptAI(b,10,true);
  for (const p of [a,b]) {
    await checkRobots(p,2,10);
    await defaultBoard(p,16);
    await fits(p);
  }
  const desktop = a.viewportSize();
  await a.setViewportSize({width:1024,height:601});
  await a.evaluate(()=>window.scrollTo(0,0));
  await defaultBoard(a,16);
  const controls = await a.locator("#tile-controls").boundingBox();
  assert.ok(controls.y+controls.height <= 601,"four-player board pushed the controls off screen");
  await a.setViewportSize(desktop);
  await b.reload();
  await checkRobots(b,2,10);
  for (const p of [a,b]) {
    await p.click("#leave");
    await p.click("#confirm-submit");
    await p.waitForSelector("#lobby");
  }
  console.log("PASS AI selection, consent, countdown cancellation, guest result and new setup after return");
}

async function boardBaseline(browser,base) {
  const p = await open(browser,base,false);
  let connections = 0, safe, mines, resize;
  const formats = [];
  await p.exposeFunction("boardConnections",()=>connections);
  await p.routeWebSocket("**/ws",socket=>{
    const number = ++connections, server = socket.connectToServer();
    socket.onMessage(data=>{
      const request = JSON.parse(data);
      if (request.type === "join") formats.push(!!request.compactCells);
      server.send(data);
    });
    server.onMessage(data=>{
      const frame = JSON.parse(data), state = frame.state;
      const send = changes => socket.send(JSON.stringify({...frame,state:{...state,revealedData:undefined,...changes}}));
      if (state?.phase === "ended" && number === 3) return send({delta:true,revealed:[],marks:[]});
      // Out-of-bounds coordinates must discard this batch and request
      // the ordinary representation on the next connection.
      if (state?.phase === "ended" && number === 4) return send({revealed:[],revealedData:"////"});
      if (state?.phase !== "playing") return socket.send(data);
      if (number === 1) {
        safe = state.revealedSafe;
        mines = state.mineCount;
        return send({delta:true,revealed:[]}); // No initial board on this socket.
      }
      socket.send(data);
      if (number !== 2) return;
      if (!state.delta) send({seq:state.seq-1,revealed:[]}); // A stale full state must not erase the board.
      else resize = () => send({seq:state.seq+3,width:state.width+1});
    });
  });
  await p.click("#practice");
  await p.click("#start");
  await p.waitForSelector(".cell.open");
  await p.locator(".cell:not(.open)").first().click({button:"right"});
  await p.waitForSelector(".cell.flag");
  assert.equal(connections,2);
  assert.equal(await p.locator(".cell.open").count(),safe);
  resize();
  await p.waitForFunction(async()=>await window.boardConnections()===3 && document.querySelector("#connection.online"));
  assert.equal(await p.locator(".cell.open").count(),safe);
  assert.equal(await p.locator(".cell.flag").count(),1);
  await resign(p);
  await p.waitForSelector("#result");
  assert.equal(connections,5,"unusable result frames must request a new baseline");
  assert.deepEqual(formats,[true,true,true,true,false]);
  assert.equal(await p.locator(".cell.mine").count(),mines);
  await p.click("#back");
  await p.waitForSelector("#lobby");
  await p.context().close();
  console.log("PASS fresh board after missing or incompatible deltas, stale state ignored and flag restored");
}

async function resultBoard(browser,base,secondBase) {
  const a = await open(browser,base,false), b = await open(browser,secondBase,true);
  const results = [];
  b.on("websocket",ws=>ws.on("framereceived",({payload})=>{
    const {state} = JSON.parse(payload);
    if (state?.phase === "ended") results.push(state);
  }));
  for (const p of [a,b]) await queue(p,"normal",2,"mega");
  await startTogether([a,b]);
  await resign(a);
  await b.waitForSelector("#result-title.win");
  const map = () => b.locator("#minimap").evaluate(canvas=>canvas.toDataURL());
  const final = await map();
  assert.ok(!results[0].delta && results[0].revealedData.length === 4*(results[0].revealedSafe+2000));
  assert.deepEqual(results[0].revealed,[]);
  await a.waitForSelector("#result");
  await a.fill("#chat-input","Good game");
  await a.press("#chat-input","Enter");
  await b.locator("#chat-log").getByText("Good game",{exact:true}).waitFor({state:"attached"});
  assert.equal(results.at(-1).delta,true);
  assert.equal(results.at(-1).revealedData,undefined);
  assert.deepEqual(results.at(-1).revealed,[]);
  assert.deepEqual(results.at(-1).marks,[]);
  assert.equal(await map(),final);
  await b.reload();
  await b.waitForSelector("#result-title.win");
  assert.ok(!results.at(-1).delta);
  assert.equal(results.at(-1).revealedData,results[0].revealedData);
  assert.equal(await map(),final);
  await returnToWaiting(a,b);
  for (const p of [a,b]) {
    await p.click("#leave");
    await p.waitForSelector("#lobby");
    await p.context().close();
  }
  console.log("PASS same final board during chat and full restore after reload");
}

async function chatExpiry(browser,base,secondBase) {
  const a = await open(browser,base,false), b = await preparePage(browser,secondBase,true);
  // The receiving phone's clock is days ahead. Only age the two chat
  // timestamps on that socket, leaving the server's cleanup timer untouched.
  await b.clock.install({time:new Date(Date.now()+3*86400000)});
  await b.routeWebSocket("**/ws",socket=>{
    const server = socket.connectToServer();
    server.onMessage(data=>{
      const frame = JSON.parse(data);
      for (const row of frame.state?.chat || []) {
        row.sentAt -= 48*3600000 - (row.text === "First" ? 60000 : 120000);
      }
      socket.send(JSON.stringify(frame));
    });
  });
  await b.goto(secondBase);
  await queue(a,"normal",3);
  await queue(b,"normal",3);
  for (const text of ["First","Second"]) {
    await a.fill("#chat-input",text);
    await a.press("#chat-input","Enter");
    await b.locator("#chat-log").getByText(text,{exact:true}).waitFor();
  }
  await b.locator("#chat-log .chat-options").first().click();
  assert.equal(await b.textContent("#chat-original"),"First");
  await b.clock.fastForward(65000);
  await b.waitForSelector("#chat-options",{state:"hidden"});
  assert.equal(await b.textContent("#chat-original"),"");
  assert.deepEqual(await b.locator("#chat-log bdi:last-child").allTextContents(),["Second"]);
  await b.clock.fastForward(65000);
  assert.equal(await b.locator("#chat-log > div").count(),0);
  assert.ok(await b.isVisible("#chat-empty"));
  assert.equal(await b.textContent("#chat-unread"),"");
  for (const p of [b,a]) {
    await p.click("#leave");
    await p.waitForSelector("#lobby");
    await p.context().close();
  }
  console.log("PASS per-line chat expiry and report dismissal without cleanup frames on a fast device clock");
}

async function pendingReady(browser,base) {
  const p = await open(browser,base,true,"en-US");
  let ready = 0, submit;
  await p.routeWebSocket("**/ws",socket=>{
    const server = socket.connectToServer();
    socket.onMessage(data=>{
      if (JSON.parse(data).type !== "ready") return server.send(data);
      ready++;
      if (ready === 1) submit = () => server.send(data);
      else if (ready === 2) socket.send(JSON.stringify({type:"error", code:"rule", error:"방 설정이 바뀌었어요. 다시 준비해 주세요."}));
      else server.send(data);
    });
  });
  await queue(p,"normal",3);
  await p.click("#ready");
  await p.evaluate(()=>{for (let i=0;i<5;i++) document.querySelector("#ready").click()});
  // The chat update must neither release nor block the pending action.
  await p.fill("#chat-input","One moment");
  await p.press("#chat-input","Enter");
  await p.locator("#chat-log").getByText("One moment",{exact:true}).waitFor();
  assert.equal(ready,1);
  assert.ok(await p.isDisabled("#ready"));
  assert.equal(await p.getAttribute("#ready","aria-busy"),"true");
  submit();
  await p.getByRole("button",{name:"Unready",exact:true}).waitFor();
  await p.click("#ready");
  await p.waitForSelector("#ready:enabled");
  assert.equal(ready,2);
  assert.equal(await p.innerText("#ready"),"Unready");
  await p.click("#ready");
  await p.getByRole("button",{name:"Ready",exact:true}).waitFor();
  assert.equal(ready,3);
  assert.equal(await p.getAttribute("#ready","aria-busy"),null);
  await p.click("#leave");
  await p.waitForSelector("#lobby");
  await p.context().close();
  console.log("PASS duplicate ready suppression through chat updates, rejection and immediate cancellation");
}

async function pendingDeparture(browser,base) {
  const p = await open(browser,base,true,"en-US");
  let connections = 0;
  await p.clock.install();
  // Let the server commit the real exit, but hold the acknowledgment
  // and close frame while the browser suspends and restores the page.
  await p.routeWebSocket("**/ws",socket=>{
    connections++;
    const server = socket.connectToServer();
    server.onMessage(data=>{
      if (JSON.parse(data).type !== "left") socket.send(data);
    });
    server.onClose(()=>{});
  });
  await queue(p,"normal",3);
  await p.click("#leave");
  assert.equal(await p.evaluate(()=>sessionStorage.getItem("mms:room")),null);
  await p.clock.fastForward(6200);
  assert.equal(await p.innerText("#connection"),"Leaving");
  assert.ok(await p.isVisible("#room"));
  await p.evaluate(()=>{
    window.dispatchEvent(new PageTransitionEvent("pagehide",{persisted:true}));
    window.dispatchEvent(new PageTransitionEvent("pageshow",{persisted:true}));
  });
  await p.waitForSelector("#lobby");
  assert.equal(connections,1,"restoring the page rejoined a room after explicit exit");

  // A missing acknowledgment without navigation must also return to the
  // lobby. The previous seat's timeout cannot shorten this one's budget.
  await queue(p,"normal",3);
  await p.clock.pauseAt(await p.evaluate(()=>Date.now()+1000));
  await p.locator("#leave").evaluate(button => button.click());
  await p.clock.fastForward(8999);
  assert.equal(await p.innerText("#connection"),"Leaving");
  assert.equal(await p.evaluate(()=>sessionStorage.getItem("mms:room")),null);
  await p.clock.fastForward(1);
  assert.ok(await p.isVisible("#lobby"));
  assert.equal(connections,2,"timeout triggered a fresh connection");
  await p.context().close();
  console.log("PASS late leave acknowledgment, nine-second timeout and page restoration without resuming a released seat");
}

async function interruptedSearch(browser, base) {
  const p = await open(browser,base,true,"en-US");
  const messages = [];
  await p.exposeFunction("searchMessageCount", () => messages.length);
  // Control only the reply timing here. Separate tests exercise actual rooms.
  await p.routeWebSocket("**/ws", socket => {
    socket.onMessage(data => {
      messages.push(JSON.parse(data));
      if (messages.length === 3) socket.close();
    });
  });
  await p.tap("#quick");
  await p.tap("#join-any");
  await p.waitForSelector('#open-match[data-status=searching]');
  await p.waitForFunction(async () => await window.searchMessageCount() >= 1);
  assert.ok(await p.isDisabled("#find"));
  assert.ok(await p.isDisabled("#join-any"));
  assert.ok(await p.isHidden("#room"));
  await p.evaluate(() => document.querySelector("#join-any").click());
  await audit(p,"searching public rooms");
  await p.keyboard.press("Escape");
  await p.waitForSelector("#match-dialog",{state:"hidden"});
  await p.waitForFunction(async () => await window.searchMessageCount() >= 2);
  await p.tap("#quick");
  await p.waitForSelector('#open-match[data-status=idle]');
  assert.ok(await p.isEnabled("#find"));
  assert.ok(await p.isHidden("#join-any-error"));
  await p.tap("#join-any");
  await p.waitForSelector('#open-match[data-status=failed]');
  assert.match(await p.textContent("#join-any-error"),/Couldn't check for open rooms/);
  assert.ok(await p.isEnabled("#find"));
  assert.ok(await p.isEnabled("#join-any"));
  const sessionMarker = messages[0].sessionMarker;
  assert.ok(sessionMarker && sessionMarker !== "none");
  const search = {type:"join",mode:"any",boardDeltas:true,compactCells:true,resultDeltas:true,eventDeltas:true,playerDeltas:true,chatDeltas:true,sessionMarker:true};
  assert.deepEqual(messages.map(({sessionMarker:marker,...message}) =>
    marker === undefined ? message : {...message,sessionMarker:marker === sessionMarker}
  ),[search,{type:"leave"},search]);
  await audit(p,"public room connection error");
  await p.context().close();
  console.log("PASS pending search, duplicate click, close, retry and connection failure");
}

async function joinAny(a,b,c) {
  await a.click("#private");
  await a.waitForSelector("#private-login-hint");
  await a.click("#switch-auth");
  await verify(a,"privatehost");
  await matchChoices(a,false);
  await a.click("#create");
  await a.click("#start");
  await a.waitForSelector("#ready");
  assert.ok(await a.isHidden("#switch-any"));
  await c.click("#quick");
  await matchChoices(c,true);
  assert.equal(await c.textContent("#join-any-label"),"열린 방 바로 입장");
  await c.click("#join-any");
  await c.waitForSelector("#join-any-error");
  assert.equal(await c.textContent("#join-any-label"),"다시 찾기");
  assert.equal(await c.evaluate(()=>document.activeElement.id),"join-any");
  assert.match(await c.textContent("#find"),/상대 찾기/);
  assert.equal(await a.locator("#seats .absent").count(),1,"joined a private room");
  await a.click("#leave");
  await a.waitForSelector("#lobby");

  const normal = await queue(a,"normal",3);
  await a.fill("#chat-input","어서 오세요");
  await a.press("#chat-input","Enter");
  await a.waitForSelector("#chat-log .p1");
  await a.click("#ready");
  await a.waitForSelector("#seats .p1 .win");
  await a.click("#switch-any");
  await a.waitForSelector("#switch-status:not(:empty)");
  assert.match(await a.textContent("#switch-status"),/이 방에서 계속/);
  assert.equal(await a.textContent("#switch-any"),"열린 방 다시 찾기");
  assert.ok(await a.isHidden("#toast"));
  await audit(a,"waiting room after empty search");
  assert.ok(await a.isEnabled("#ready"));
  assert.equal(await a.textContent("#invite-code"),normal);
  assert.ok(await a.isVisible("#seats .p1 .win"), "failed transfer cleared ready");

  const hardcore = await queue(b,"hardcore",2,"easy");
  assert.equal(await b.locator("#chat-log > div").count(),0);
  await b.fill("#chat-input","old room");
  await b.press("#chat-input","Enter");
  await b.waitForSelector("#chat-log .p1");
  await b.fill("#chat-input","old draft");
  // The original dialog is still open. Retry without reselecting any option.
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
  assert.equal(await b.inputValue("#chat-input"),"");
  assert.equal(await b.locator("#chat-log > div").count(),0,"quick join must not disclose earlier chat");
  await a.waitForSelector("#seats .p2:not(.absent)");
  assert.ok(await a.isHidden("#switch-status"));
  assert.equal(await a.textContent("#switch-any"),"열린 방 바로 입장");
  await c.click("#quick");
  assert.ok(await c.isHidden("#join-any-error"));
  await c.click("#join-any");
  await c.waitForSelector("#seats .p3 .me");
  assert.equal(await c.textContent("#invite-code"),normal);
  await a.waitForSelector("#seats .p3:not(.absent)");
  assert.ok(await a.isVisible("#seats .p1 .host"));
  assert.ok(await c.isHidden("#room-settings"));
  await a.click("#room-settings");
  assert.ok(await a.isDisabled('#room-capacity option[value="2"]'));
  await a.selectOption("#room-game-mode","hardcore");
  await a.click("#room-settings-cancel");
  assert.ok(await a.isVisible("#seats .p1 .win"),"canceling a draft cleared readiness");
  await changeSettings(a,"hardcore",4,"hard");
  for (const p of [a,b,c]) {
    await p.waitForSelector('#room[data-rules="hardcore"] #seats[data-count="4"]');
    assert.match(await p.textContent("#waiting-info"),/16×16/);
    assert.equal(await p.locator("#seats .win").count(),0);
    assert.equal(await p.textContent("#invite-code"),normal);
  }
  await c.click("#leave");
  await c.waitForSelector("#lobby");
  assert.notEqual(await queue(c,"normal",3),normal,"old queue still offered the modified room");
  await c.click("#leave");
  await c.waitForSelector("#lobby");
  assert.equal(await queue(c,"hardcore",4,"hard"),normal,"new queue did not offer the modified room");
  await a.click("#leave");
  await a.waitForSelector("#lobby");
  await b.waitForSelector("#seats .p2 .host");
  // The remaining humans keep p2 and p3 even after the table shrinks.
  await changeSettings(b,"normal",2,"easy");
  await c.waitForSelector('#seats[data-count="2"] .p3 .me');
  assert.equal(await c.locator("#seats .absent").count(),0);
  await Promise.all([b,c].map(p=>p.click("#ready")));
  await b.waitForSelector("#countdown");
  await c.waitForSelector("#countdown");
  await c.click("#ready");
  await b.waitForSelector("#countdown",{state:"hidden"});
  assert.ok(await b.isVisible("#waiting"));
  await Promise.all([b,c].map(p=>p.click("#leave")));
  await Promise.all([b,c].map(p=>p.waitForSelector("#lobby")));
  console.log("PASS public quick join, host transfer, room resizing, queue migration and countdown cancellation");
}

async function privateStun(player, other) {
  // Observe insertion, not timing. A slow browser may finish the short
  // animation before the other player's socket delivers its update.
  for (const page of [player,other]) await page.evaluate(()=>{
    const mineSteps = [];
    const observer = new MutationObserver(changes=>{
      for (const change of changes) for (const n of change.addedNodes) {
        if (n.matches(".board-step.injured") && n.querySelector("canvas.avatar")) mineSteps.push(n.dataset.i);
      }
    });
    observer.observe(document.querySelector(".board-steps"),{childList:true});
    window.mineSteps = () => { observer.disconnect(); return mineSteps; };
  });
  // Choose a closed neighbor of a number, preferring a guaranteed mine.
  // Only use the public board, never a server-side mine map.
  while (await player.isHidden("#stun")) {
    const index = await player.evaluate(()=>{
      const cells = [...document.querySelectorAll("#board .cell")];
      const width = Number(document.getElementById("board").style.getPropertyValue("--cols"));
      let target, best = 0;
      for (const [i,node] of cells.entries()) {
        const count = Number(node.textContent);
        if (!count) continue;
        const neighbors = cells.filter((c,j)=>!c.classList.contains("open") &&
          Math.abs(j%width-i%width)<=1 && Math.abs(Math.floor(j/width)-Math.floor(i/width))<=1);
        if (neighbors.length && count/neighbors.length > best) {
          target = neighbors[0].dataset.i;
          best = count/neighbors.length;
        }
      }
      return target;
    });
    assert.ok(index,"expected an unopened neighbor");
    await player.click('.cell[data-i="'+index+'"]');
    await player.waitForSelector('.cell.open[data-i="'+index+'"]');
  }
  const hit = await player.locator(".cell.mine").getAttribute("data-i");
  await other.waitForSelector("#players .score.p1 .avatar.cat-hit");
  assert.deepEqual(await player.evaluate(()=>window.mineSteps()),[hit]);
  assert.deepEqual(await other.evaluate(()=>window.mineSteps()),[]);
  assert.equal(await other.locator("#players .cat-hit").count(),1);
  assert.equal(await player.locator("#players .cat-hit").count(),0);
  assert.match(await player.textContent("#stun-time"),/^[12]\.\d/);
  assert.equal(await player.locator("#tools button:disabled").count(),4);
  const target = await player.locator(".cell:not(.open)").first().getAttribute("data-i");
  const tile = '.cell[data-i="'+target+'"]';
  await player.keyboard.press("2");
  await player.dispatchEvent(tile,"contextmenu");
  await player.dispatchEvent(tile,"click");
  assert.equal(await player.getAttribute("[data-tool=reveal]","aria-pressed"),"true");
  assert.ok(await other.isHidden("#stun"));
  assert.equal(await other.locator(".cell.mine").count(),0);
  await other.click('.cell[data-i="'+hit+'"]',{button:"right"});
  await other.waitForSelector('.cell.flag[data-i="'+hit+'"]');
  assert.ok(await player.isVisible("#stun"));
  await audit(player,"private mine stun");
  await player.waitForSelector("#stun",{state:"hidden"});
  await other.waitForSelector("#players .cat-hit",{state:"detached"});
  assert.equal(await player.locator(tile+".open,"+tile+".flag").count(),0);
  assert.equal(await player.locator("#tools button:enabled").count(),4);
  await player.click(tile,{button:"right"});
  await player.waitForSelector(tile+".flag");
  console.log("PASS private stun, opponent-only cat reaction, hidden mine position and automatic recovery");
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
  await privateStun(a,b);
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
  await startTogether(group);
  for (const p of group) {
    await p.waitForSelector("#players .p4");
    await p.waitForSelector(".cell.zero.start[data-i='5050']");
    assert.ok(await p.isVisible("#idle"));
    assert.ok(await p.isHidden("#pool-limit"));
    assert.equal(await p.textContent("#multiplier"),"×1.0");
    assert.ok(await p.isVisible("#map-panel"));
    await defaultBoard(p,100);
    assert.equal(await p.locator("#board-nav [data-pan]:visible:enabled").count(),4);
    assert.ok(await p.locator(".cell").count() < 1500,"mounted the entire 10,000-cell board");
    await fits(p);
  }
  await audit(c,"small four-player mega game");
  await audit(a,"desktop four-player mega game");
  // Keep the same patch of a large board within reach when rotating a phone.
  await d.click("#map",{position:{x:32,y:39}});
  await d.evaluate(()=>window.scrollTo(0,0));
  const center=await d.locator("#viewport").evaluate(v=>[
    (v.scrollLeft+v.clientWidth/2)/v.scrollWidth,(v.scrollTop+v.clientHeight/2)/v.scrollHeight]);
  for (const [width,height] of [[320,568],[568,320],[740,360],[844,390],[390,844]]) {
    await d.setViewportSize({width,height});
    await fits(d);
    await defaultBoard(d,100,100,false);
    await d.waitForFunction(([x,y])=>{
      const v=document.getElementById("viewport");
      return Math.abs(v.scrollLeft+v.clientWidth/2-x*v.scrollWidth)<3 &&
        Math.abs(v.scrollTop+v.clientHeight/2-y*v.scrollHeight)<3;
    },center);
    const board = await d.locator("#viewport").boundingBox();
    const tools = await d.locator("#tile-controls").boundingBox();
    assert.ok(board.y >= 0 && board.height >= 115 && board.y+board.height <= height,
      "board clipped at "+width+"×"+height);
    if (width>=660) assert.ok(board.height>=height-120,"menu took space from the landscape board");
    assert.ok(tools.x >= 0 && tools.y >= 0 && tools.x+tools.width <= width && tools.y+tools.height <= height,
      "tile controls clipped at "+width+"×"+height);
  }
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
  await a.click("#map",{position:{x:1,y:1}});
  await a.waitForSelector(".cell[data-i='0']");
  await a.waitForSelector("[data-pan=left]:disabled");
  assert.ok(await a.isDisabled("[data-pan=up]"));
  assert.ok(await a.isEnabled("[data-pan=down]"));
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
  await a.waitForSelector("[data-pan=right]:disabled");
  assert.ok(await a.isDisabled("[data-pan=down]"));
  await a.click("#recenter");
  await b.tap("#zoom");
  await b.tap("#recenter");
  await b.waitForSelector(".cell.zero.start[data-i='5050']");
  for (const p of [a,b,c]) await resign(p);
  await d.waitForSelector("#result-title.win");
  await audit(d,"four-player result");
  await returnToWaiting(...group);
  await startTogether(group);
  await Promise.all(group.map(p=>p.waitForSelector("#tools")));
  await Promise.all(group.map(p=>p.click("#leave")));
  await Promise.all(group.map(p=>p.click("#confirm-submit")));
  for(const p of group) await p.waitForSelector("#lobby");
  console.log("PASS 4-player 100×100, map, keyboard, private updates, resume and new round");
}

const wingThresholds = [["robot","100,000"],["demon","500,000"],["angel","1,000,000"]];

async function legacyLinks(browser, base, secondBase) {
  const a = await open(browser,base,false);
  const b = await open(browser,secondBase,true,"en-US");
  await b.setViewportSize({width:320,height:700});
  for (const [page,name,sub] of [[a,"LegacyCat","firstcat"],[b,"OldPlayer","secondcat"]]) {
    await page.click("#account");
    await authView(page,false);
    await page.fill("#name",name);
    await page.fill("#password","legacy-cat-secret");
    await page.click("#auth-submit");
    await page.waitForSelector("#auth",{state:"hidden"});
    assert.equal(await page.textContent("#account-label"),name);
    await page.click("#achievements");
    await page.waitForSelector("#achievement-empty");
    assert.ok(await page.isHidden("#achievement-count"));
    assert.equal(await page.locator("#achievement-list li").count(),0);
    await audit(page,page === b ? "empty mobile achievements" : "empty achievements");
    await page.keyboard.press("Escape");
    await page.click("#account");
    await page.waitForSelector("#profile-actions");
    const accountId = await page.inputValue("#account-id");
    await audit(page,page === b ? "mobile password-only account" : "password-only account");
    assert.ok(await page.isVisible("#link-info") && await page.isHidden("#reset-password"));
    assert.equal(await page.textContent("#link-google"),page === b ? "Add Google account" : "Google 계정 추가");
    await page.click("#link-google");
    await verify(page, sub);
    await page.waitForSelector("#manage-verified");
    assert.ok((await page.textContent("#manage-verified")).includes(sub+"@gmail.com"));
    if (page === b) {
      await audit(page,"mobile Google link in Account");
      await page.fill("#current-password","wrong-password");
      await page.click("#manage-submit");
      await page.waitForSelector("#manage-error");
      assert.equal((await (await page.request.get(secondBase+"/api/auth/session")).json()).user.google,false);
    }
    await page.fill("#current-password","legacy-cat-secret");
    await page.click("#manage-submit");
    await page.waitForSelector("#profile-actions");
    assert.equal(await page.inputValue("#account-id"),accountId);
    assert.ok(await page.isVisible("#reset-password"));
    assert.ok(await page.isHidden("#link-info"));
    await page.click('[aria-controls="overview"]');
    await page.waitForSelector("#score-coverage");
    assert.equal(await page.textContent("#total-games"),"15");
    assert.equal(await page.textContent("#average-score"),"13,375.3");
    assert.equal(await page.textContent("#best-score"),"35,145.6");
    assert.equal(await page.textContent("#lowest-score"),"-30.0");
    assert.equal(await page.textContent("#total-score"),"26,750.6");
    assert.equal(await page.locator("#profile .reward-progress, #stats-rewards").count(),0);
    assert.ok(await page.locator("#score-rows td").evaluateAll(cells => cells.every(cell => {
      const range = document.createRange();
      range.selectNodeContents(cell);
      return range.getClientRects().length === 1;
    })), "large board scores should stay on a single line");
    assert.ok(await page.isHidden("#play-averages"));
    await page.click('[data-group="byLevel"]');
    assert.ok(await page.isVisible('#score-rows [data-category="unknown"]'));
    await page.click('[data-group="bySetup"]');
    assert.equal(await page.locator("#score-rows tr").count(),1);
    assert.ok(await page.isVisible('#score-rows [data-category="unknown"]'));
    await fits(page);
    await audit(page, page === b ? "partial history mobile" : "partial history");
    await page.click('[aria-controls="recent"]');
    await page.click("#score-trend button:first-child");
    assert.match(await page.textContent("#trend-value"),/-30.0/);
    assert.ok(await page.isVisible("#history li:last-child.selected"));
    await page.click("#account-tab");
    await page.click("#logout");
    await page.waitForSelector("#profile",{state:"hidden"});
    await page.click("#account");
    await verify(page, sub);
    await page.waitForSelector("#auth",{state:"hidden"});
    assert.equal(await page.textContent("#account-label"),name);
    await openPerks(page);
    assert.equal(await page.locator("#cat-options .reward-progress").count(),4);
    assert.deepEqual(await page.locator("#special-list li").evaluateAll(items=>items.map(item=>item.dataset.reward)),
      Object.keys(specialPerks));
    assert.deepEqual(await page.locator("#special-list small").allTextContents(),Object.keys(specialPerks).map(()=>"???"));
    assert.ok(await page.isVisible('#streak-list [data-reward="quick10"][data-status="locked"]'));
    assert.deepEqual(await page.locator("#wins-list li").evaluateAll(items=>items.map(item=>item.dataset.reward)),
      ["wins100","wins200","wins500","wins1000"]);
    assert.deepEqual(await page.locator("#streak-meter").evaluate(el=>[el.value,el.max]),[0,10]);
    assert.match(await page.textContent("#wings-target"),/73,249\.4/);
    assert.equal(await page.locator("#wings-list > li").count(),wingThresholds.length);
    assert.deepEqual(await page.locator("#wings-meter").evaluate(el=>[el.value,el.max]),[26750.6,100000]);
    for (const [id,points] of wingThresholds) {
      const wing = page.locator('#wings-list [data-wing="'+id+'"]');
      assert.equal(await wing.getAttribute("data-status"),"locked");
      assert.ok((await wing.textContent()).includes(points));
      assert.ok(await wing.locator('canvas[data-decoration="'+id+'"]').isVisible());
    }
    if (page === b) assert.doesNotMatch(await page.textContent("#cat-options"),/[가-힣]|undefined/);
    await catDialogFits(page,"#customizer");
    await audit(page, page === b ? "mobile perks" : "desktop perks");
    await page.context().close();
  }
  console.log("PASS Google linking after password login, legacy totals, reward cards and history");
}

async function claimAchievement(page,id,balance) {
  const selector = '#achievement-list [data-achievement="'+id+'"]';
  const pending = page.locator(selector+'[data-status="pending"] button');
  await pending.waitFor();
  const [response] = await Promise.all([page.waitForResponse("**/api/perks/claim"),pending.click()]);
  assert.equal(response.status(),200);
  const profile = await response.json();
  assert.equal(profile.coins,balance);
  assert.equal(profile.achievements[id].coins,5);
  assert.ok(profile.achievements[id].claimedAt && profile.inventory[id]);
  await page.waitForSelector(selector+'[data-status="claimed"]');
  assert.equal(await page.locator(selector+" button").count(),0);
  assert.equal(await page.textContent("#achievement-wallet b"),String(balance));
}

async function quickReward(browser, base, secondBase) {
  const a = await open(browser,base,false);
  const b = await open(browser,secondBase,true);
  await a.click("#account");
  await a.fill("#name","QuickCat");
  await a.fill("#password","legacy-cat-secret");
  await a.click("#auth-submit");
  await a.waitForSelector("#auth",{state:"hidden"});
  assert.ok(await b.isHidden("#achievements"));
  await a.click("#achievements");
  await a.waitForSelector('#achievement-list [data-achievement="wins500"]');
  assert.equal(await a.locator('#achievement-list [data-status="claimed"]').count(),3);
  assert.equal(await a.locator("#achievement-list button").count(),0);
  assert.equal(await a.textContent("#achievement-wallet b"),"10");
  assert.ok(await a.isHidden("#achievement-count"));
  await audit(a,"legacy achievements");
  await a.keyboard.press("Escape");
  await openPerks(a);
  assert.deepEqual(await a.locator("#wins-meter").evaluate(el=>[el.value,el.max]),[990,1000]);
  assert.deepEqual(await a.locator("#wins-list li").evaluateAll(items=>items.map(item=>item.dataset.status)),
    ["available","available","available","locked"]);
  await a.click("[data-tab=head]");
  await a.waitForSelector("#cat-trophy");
  assert.ok(await a.isDisabled("#cat-trophy"));
  await audit(a,"unearned trophy");
  await a.click("[data-tab=perks]");
  for (const n of [100,200,500]) assert.ok(await a.isEnabled("#cat-wins"+n));
  assert.ok(await a.isDisabled("#cat-wins1000"));
  assert.match(await a.textContent("#wins-target"),/10승 남음/);
  const set = '[data-neck="medal"][data-glasses="comet"][data-effect="fireworks"]';
  await a.getByRole("button",{name:"모두 착용"}).click();
  await a.waitForSelector('#cat-preview [data-head=""]'+set);
  assert.equal(await a.locator('#wins-list [aria-pressed="true"] .perk-state:has-text("착용 중")').count(),3);
  await audit(a,"existing quick win rewards");
  await a.click("[data-tab=face]");
  assert.ok(await a.isChecked('#glasses input[value="comet"]'));
  await a.click("[data-tab=extras]");
  assert.ok(await a.isChecked('#neck input[value="medal"]'));
  await a.click("[data-tab=effects]");
  assert.ok(await a.isChecked('#effect input[value="fireworks"]'));
  await a.keyboard.press("Escape");
  const code = await queue(a,"normal",2);
  assert.equal(await queue(b,"normal",2),code);
  for (let n=1; n<=11; n++) {
    if(n>1) await returnToWaiting(a,b);
    await startTogether([a,b]);
    await Promise.all([a,b].map(page=>page.waitForSelector("#resign")));
    if (n===1) await privateStun(a,b);
    await resign(n===11 ? a : b);
    await a.waitForSelector("#result-streak");
    await b.waitForSelector("#result");
    const info = await (await a.request.get(base+"/api/profile")).json();
    assert.equal(info.coins,10+6*Math.min(n,10));
    assert.equal(info.recent[0].coinsEarned,n===11 ? undefined : 6);
    assert.equal(await a.isVisible("#result-coins"),n!==11);
    assert.ok(await b.isHidden("#result-coins"),"guest received a reward");
    assert.equal(info.quickStreak,n===11 ? 0 : n);
    assert.equal(info.bestQuickStreak,Math.min(10,n));
    assert.equal(!!info.achievements.quick10,n>=10);
    assert.equal(info.byRoomType.quick.wins,990+Math.min(10,n));
    assert.equal(info.wins,info.byRoomType.quick.wins+100);
    assert.equal(!!info.achievements.wins1000,n>=10);
    assert.ok(info.achievements.detector.earnedAt);
    assert.ok(!info.inventory.detector && !info.inventory.quick10 && !info.inventory.wins1000);
    assert.equal((await a.textContent("#result-streak")).includes("폭발물 탐지기"),n===1);
    if (n===1) {
      assert.deepEqual(Object.keys(info.perkConditions),["detector"]);
      assert.match(info.perkConditions.detector.ko,/가장 많이/);
      assert.equal(await a.textContent("#result-streak .unlock-condition"),info.perkConditions.detector.ko);
    }
    if(n===10){
      assert.match(await a.textContent("#result-streak"),/#1/);
      assert.match(await a.textContent("#result-streak"),/황금 월계관/);
      await audit(a,"quick streak prize");
    }
  }
  const summary = a.waitForResponse(response => response.url() === base+"/api/profile?view=perks");
  const receipt = a.waitForResponse("**/api/perks/ack");
  await Promise.all([a,b].map(async page=>{await page.click("#back");await page.waitForSelector("#lobby")}));
  await a.waitForSelector('#perk-unlocks [data-perk="detector"]');
  const badges = await (await summary).json();
  assert.deepEqual(Object.keys(badges).sort(),["achievements","pendingPerks","perkConditions"]);
  assert.equal(badges.pendingPerks.detector,badges.achievements.detector.earnedAt);
  assert.ok((await receipt).ok());
  assert.ok(await b.isHidden("#perk-notice"));
  for (const id of ["quick10","wins1000","detector"]) {
    assert.ok(await a.isVisible('#perk-unlocks [data-perk="'+id+'"] canvas'));
  }
  const profile = await (await a.request.get(base+"/api/profile")).json();
  assert.equal(profile.pendingPerks,undefined);
  assert.equal(await a.textContent("#achievement-count"),"3");
  const condition = profile.perkConditions.detector;
  assert.deepEqual(badges.perkConditions.detector,condition);
  const card = '#perk-unlocks [data-perk="detector"]';
  assert.equal(await a.textContent(card+" .unlock-condition"),condition.ko);
  await audit(a,"lobby unlocks from multiple rounds");
  await a.hover("#achievements");
  await audit(a,"achievement tooltip and badge");
  await a.setViewportSize({width:320,height:640});
  await language(a,"en");
  await lobbyFits(a);
  assert.equal(await a.textContent(card+" .unlock-condition"),condition.en);
  await audit(a,"mobile lobby unlocks");
  await a.click(card);
  await a.waitForSelector('[data-achievement="detector"] button:focus');
  assert.equal(await a.locator("#achievement-list li").count(),6);
  assert.equal(await a.locator('[data-achievement="laser"]').count(),0);
  assert.ok((await a.textContent("#achievement-list")).includes(condition.en));
  assert.doesNotMatch(await a.textContent("#achievement-dialog"),/[가-힣]|undefined/);
  await catDialogFits(a,"#achievement-dialog");
  await audit(a,"mobile achievement claims");
  await a.keyboard.press("Escape");
  await a.click("#perk-dismiss");
  await a.waitForSelector("#perk-notice",{state:"hidden"});
  await a.reload();
  await a.waitForSelector("#achievement-count:visible");
  assert.equal(await a.textContent("#achievement-count"),"3");
  assert.ok(await a.isHidden("#perk-notice"));
  await openPerks(a);
  assert.equal(await a.textContent("#cat-detector small"),condition.en);
  assert.equal(await a.textContent("#cat-laser small"),"???");
  assert.ok(await a.isVisible('#special-list li[data-status="pending"] #cat-detector'));
  await a.click("[data-tab=head]");
  assert.ok(await a.isDisabled("#cat-trophy"));
  await a.keyboard.press("Escape");
  await a.click("#achievements");
  await claimAchievement(a,"detector",75);
  assert.equal(await a.textContent("#achievement-count"),"2");
  await claimAchievement(a,"quick10",80);
  await claimAchievement(a,"wins1000",85);
  assert.ok(await a.isHidden("#achievement-count"));
  await a.keyboard.press("Escape");
  await language(a,"ko");
  await a.setViewportSize({width:1366,height:768});
  await a.click("#record");
  await a.waitForSelector("#quick-streak");
  assert.match(await a.textContent("#quick-streak"),/공개 대전 · 현재 0연승 · 최고 10연승/);
  await a.keyboard.press("Escape");
  await openPerks(a);
  await a.waitForSelector('#streak-list [data-status="available"]');
  assert.equal(await a.locator('#wins-list [data-status="available"]').count(),4);
  assert.ok(await a.isHidden("#streak-meter"));
  assert.ok(await a.isHidden("#wins-meter"));
  assert.equal(await a.locator("#wins-list .item-lock, #streak-list .item-lock").count(),0);
  await a.click("#cat-detector");
  await a.waitForSelector('#cat-preview [data-left="detector"]');
  await a.click("[data-tab=hands]");
  assert.ok(await a.isChecked('#left [value="detector"]'));
  assert.equal(await a.getAttribute('#left input[value="detector"]',"aria-description"),condition.ko);
  await a.click("#right-hand");
  await a.check('#right [value="detector"]');
  await a.click("[data-tab=perks]");
  await a.click("#cat-detector");
  await a.waitForSelector('#cat-preview [data-left=""][data-right=""]');
  assert.equal(await a.textContent("#coin-balance:visible"),"85");
  for (const n of [100,200,500,1000]) await a.click("#cat-wins"+n);
  const full = set+'[data-head="laurel"]';
  await a.waitForSelector("#cat-preview "+full);
  await a.click("#streak-list button");
  await a.waitForSelector('#cat-preview [data-head="trophy"]'+set);
  assert.equal(await a.getAttribute("#cat-wins1000","aria-pressed"),"false");
  await a.click("#cat-undo");
  await a.waitForSelector("#cat-preview "+full);
  assert.equal(await a.getAttribute("#cat-wins1000","aria-pressed"),"true");
  await audit(a,"all win rewards equipped");
  await a.click("[data-tab=looks]");
  await a.click(".slot:first-of-type .look-card");
  await a.click("#cat-save");
  await a.waitForSelector("#cat-badge "+full);
  await a.reload();
  await a.waitForSelector("#cat-badge "+full);
  assert.ok(await a.isHidden("#perk-notice"));
  await openPerks(a);
  assert.equal(await a.textContent("#cat-detector small"),condition.ko);
  await a.keyboard.press("Escape");
  await a.click("#customize");
  await a.waitForSelector(".slot:first-of-type "+full);
  await a.click("[data-tab=head]");
  assert.ok(await a.isChecked('#head input[value="laurel"]'));
  await a.check('#head input[value="trophy"]');
  await a.waitForSelector('#cat-preview [data-head="trophy"]');
  await audit(a,"earned trophy");
  await a.click("#cat-save");
  await a.waitForSelector('#cat-badge [data-head="trophy"]');
  await a.reload();
  await a.waitForSelector('#cat-badge [data-head="trophy"]');

  // Spend match rewards while keeping the equipped trophy, glasses and medal.
  await a.click("#customize");
  for (const [part,item,price,balance] of [
    ["fur","koi",30,55], ["mood","smug",15,40], ["palette","sunset",20,20]
  ]) {
    await a.click("#cat-shop");
    await a.click('#shop-filters [data-filter="'+part+'"]');
    await unlockShopItem(a,part+":"+item,price,balance);
  }
  const look = set+'[data-head="trophy"][data-fur="koi"][data-mood="smug"]';
  const colored = look+'[data-hat="sunset"][data-frame="sunset"][data-lens="sunset"][data-accent="sunset"]';
  await a.waitForSelector("#cat-preview "+colored);
  await a.click("#cat-undo");
  await a.waitForSelector("#cat-preview "+look+'[data-hat=""][data-frame=""][data-lens=""][data-accent=""]');
  await a.click("#cat-redo");
  for (const [tab,slot] of [["head","hat"],["face","frame"],["face","lens"],["extras","accent"]]) {
    await a.click('#cat-menu [data-tab="'+tab+'"]');
    assert.ok(await a.isChecked('#cat-options [name="'+slot+'"][value="sunset"]'));
    assert.equal(await a.locator('#cat-options [name="'+slot+'"][value="nebula"]').count(),0);
  }
  await a.click("#cat-save");
  await a.waitForSelector("#cat-badge "+colored);
  await a.reload();
  await a.waitForSelector("#cat-badge "+colored);
  await queue(a,"normal",2,"mega");
  await queue(b,"normal",2,"mega");
  await b.waitForSelector("#seats "+colored);
  await startTogether([a,b]);
  await Promise.all([a,b].map(async page=>{
    await page.waitForSelector("#resign");
    await defaultBoard(page,100);
  }));
  await resign(b);
  await a.waitForSelector("#result-streak .unlock-condition");
  assert.match(await a.textContent("#result-streak strong"),/전장/);
  const earned = await (await a.request.get(base+"/api/profile")).json();
  assert.ok(earned.achievements.battlefield && !earned.inventory.battlefield);
  assert.equal(earned.quickBoards,undefined);
  assert.match(earned.perkConditions.battlefield.ko,/공개 대전/);
  assert.match(earned.perkConditions.battlefield.en,/100×100/);
  await a.click("#back");
  await a.click('#perk-unlocks [data-perk="battlefield"]');
  await claimAchievement(a,"battlefield",earned.coins+5);
  await a.click("#achievement-perks");
  await a.waitForSelector("#cat-battlefield");
  assert.equal(await a.textContent("#cat-battlefield small"),earned.perkConditions.battlefield.ko);
  await a.click("#cat-battlefield");
  await a.click("[data-tab=effects]");
  assert.ok(await a.isChecked('#effect input[value="battlefield"]'));
  await a.click("#cat-save");
  await a.waitForSelector('#cat-badge [data-effect="battlefield"]');
  await a.reload();
  await a.waitForSelector('#cat-badge [data-effect="battlefield"]');
  await Promise.all([a,b].map(page=>page.context().close()));
  console.log("PASS Battlefield unlock, lobby notice and saved effect on a Normal Mega quick win");
  console.log("PASS quick win rewards, 10-win streak, paid coats, moods and shared palettes after reload and in remote seats");
}

function notificationAck(member) {
  return member.context().waitForEvent("response", {
    predicate:r => r.url().endsWith("/api/inbox/ack") && r.ok(), timeout:8000
  });
}

async function checkRecipient(admin, form, name, found = true) {
  const status = "#"+form+"-lookup";
  await admin.fill("#"+form+"-name",name);
  assert.equal(await admin.textContent(status),"");
  const [response] = await Promise.all([
    admin.waitForResponse("**/api/auth/recipient"),
    admin.click("#"+form+"-check")
  ]);
  assert.equal(response.status(),found ? 200 : 404);
  assert.deepEqual(response.request().postDataJSON(),{name});
  await admin.waitForSelector(status+'[data-state="'+(found ? "found" : "error")+'"]:not(:empty)');
  assert.ok(await admin.isHidden("#confirm"));
}

const giftBatch = [["head","trophy"],["hand","fish"],["neck","medal"],["effect","cosmos"],["decoration","early"]];

async function adminMail(admin, member, name, memberID) {
  await admin.click("#mail");
  await admin.waitForSelector("#inbox-empty");
  await audit(admin,"empty admin inbox");
  await admin.click("#message-compose");
  await admin.waitForSelector("#message-text");
  assert.ok(await admin.isChecked("#message-private"));
  assert.ok(await admin.isHidden("#message-guests"));
  assert.ok(await admin.isHidden("#message-deadline") && await admin.isDisabled("#message-deadline"));
  await checkRecipient(admin,"message",name);
  await admin.check("#message-all");
  assert.ok(await admin.isHidden("#message-check"));
  await admin.check("#message-private");
  assert.equal(await admin.textContent("#message-lookup"),"");
  await checkRecipient(admin,"message",memberID);
  await fits(admin);
  await audit(admin,"compose admin message");
  async function send(text) {
    await admin.fill("#message-text",text);
    await admin.click("#message-send");
    await admin.click("#confirm-submit");
    await admin.waitForSelector("#message-status:not(:empty)");
    assert.equal(await admin.textContent("#message-lookup"),"");
  }

  // A gift and a message arrived while signed out. Dismissing either popup
  // must leave its entry unread but never replay it on the next page load.
  let lobbyReads = 0;
  const countLobby = request=>{
    if (request.url().endsWith("/api/announcements/latest")) lobbyReads++;
  };
  member.on("request",countLobby);
  const offline = "첫 접속을 환영해요!";
  await send(offline);
  assert.ok(await member.isHidden("#mail-alert"));
  await Promise.all([notificationAck(member),login(member,false,"gift-password")]);
  const first = await member.innerText("#mail-alert");
  await fits(member);
  await audit(member,"mobile inbox notification");
  await Promise.all([notificationAck(member),member.click("#mail-dismiss")]);
  const both = first + await member.innerText("#mail-alert");
  assert.ok(both.includes(offline) && both.includes("얼리어답터 날개"));
  await member.click("#mail-dismiss");
  await member.reload();
  await member.waitForSelector("#mail-unread");
  assert.equal(await member.textContent("#mail-unread"),String(giftBatch.length+1));
  member.off("request",countLobby);
  assert.equal(lobbyReads,0,"personal mail fetched an unchanged lobby");
  await member.click("#mail");
  await member.waitForSelector('#inbox-list li[data-item="decoration:early"]');
  assert.equal(await member.locator("#inbox-list li").count(),giftBatch.length+1);
  assert.equal(await member.textContent('#inbox-list li[data-item="effect:cosmos"] .mail-body'),
    "주변 효과 · 우주의 지배자");
  assert.match(await member.textContent("#inbox-list"),/얼리어답터 날개/);
  assert.ok((await member.textContent("#inbox-list")).includes(offline));
  assert.ok(await member.isHidden("#message-compose"));
  await member.waitForSelector("#mail-unread",{state:"hidden"});
  await fits(member);
  await audit(member,"received gifts and messages");
  await member.keyboard.press("Escape");
  assert.ok(await member.isHidden("#mail-alert"));

  // Two live tabs see the same badge. Only the tab that displays the
  // notification acknowledges it, and opening it clears both badges.
  const tab = await member.context().newPage();
  tab.setDefaultTimeout(8000);
  // A server without the optional lobby hint still needs a regular lookup.
  await tab.route("**/api/notifications",async route=>{
    const response = await route.fetch();
    const headers = response.headers();
    assert.equal(headers["x-mms-lobby-post"],"0");
    delete headers["x-mms-lobby-post"];
    await route.fulfill({response,headers});
  },{times:1});
  const [fallback] = await Promise.all([tab.waitForResponse("**/api/announcements/latest"),tab.goto(member.url())]);
  assert.deepEqual(await fallback.json(),{entry:null});
  const online = "새 소식 <b>고양이</b>\n함께해요!";
  await admin.fill("#message-name",name);
  const [ack] = await Promise.all([notificationAck(member),send(online)]);
  const shown = ack.request().frame().page();
  const tabs = [member,tab];
  await Promise.all(tabs.map(p=>p.waitForSelector("#mail-unread")));
  assert.ok((await shown.textContent("#mail-alert")).includes("<b>고양이</b>"));
  assert.ok(await tabs.find(p=>p!==shown).isHidden("#mail-alert"));
  await shown.click("#mail-open");
  await shown.waitForSelector("#inbox-list li");
  assert.equal(await shown.locator("#inbox-list li").count(),giftBatch.length+2);
  assert.ok((await shown.textContent("#inbox-list li:first-child")).includes(online));
  await Promise.all(tabs.map(p=>p.waitForSelector("#mail-unread",{state:"hidden"})));
  await shown.keyboard.press("Escape");
  await tab.close();
  console.log("PASS queued gift and message notifications, unread history and a single alert across live tabs");
}

async function announcement(admin, member, browser, secondBase) {
  const visitor = await open(browser,secondBase,true);
  const guest = await open(browser,secondBase,false);
  await guest.click("#nickname");
  await guest.fill("#name","GuestCat");
  await guest.click("#auth-submit");
  await guest.waitForSelector("#auth",{state:"hidden"});
  const reloadGuest = p => Promise.all([
    p.waitForResponse(r=>r.url()===secondBase+"/api/notifications" && r.ok()),
    p.reload()
  ]);
  await Promise.all([visitor,guest].map(reloadGuest));
  assert.match(await guest.textContent("#nickname-text"),/GuestCat/);
  const text = "새로운 대회가 시작됩니다!";
  assert.ok(await member.isHidden("#lobby-notice"),"private mail appeared as an announcement");
  const sends = [];
  admin.on("request", request=>{
    if (request.url().endsWith("/api/auth/announcement")) sends.push(request.postDataJSON());
  });
  await admin.check("#message-all");
  assert.ok(await admin.isVisible("#message-guests") && !await admin.isChecked("#message-guests"));
  assert.ok(await admin.isHidden("#message-deadline") && await admin.isDisabled("#message-deadline"));
  assert.ok(await admin.isHidden("#message-name") && await admin.isDisabled("#message-name"));
  await admin.waitForSelector("#message-scope-note");
  await admin.fill("#message-text",text);
  await fits(admin);
  await audit(admin,"compose announcement");
  await admin.click("#message-send");
  const confirmation = await admin.textContent("#confirm-text");
  assert.match(confirmation,/all members/i);
  assert.ok(confirmation.includes(text));
  await audit(admin,"confirm announcement");
  await admin.click('#confirm [value="cancel"]');
  assert.equal(sends.length,0);
  assert.equal(await admin.inputValue("#message-text"),text);
  await admin.click("#message-send");
  await Promise.all([notificationAck(admin),notificationAck(member),admin.click("#confirm-submit")]);
  assert.deepEqual(sends,[{text}]);
  await admin.waitForSelector("#message-status:not(:empty)");
  assert.ok(await admin.isChecked("#message-private"));
  for (const p of [visitor,guest]) assert.ok(await p.isHidden("#mail-alert"));
  for (const page of [admin,member]) {
    await page.waitForSelector("#mail-alert[data-announcement]");
    assert.equal(await page.textContent("#mail-alert .mail-body"),text);
  }
  assert.match(await admin.textContent("#mail-alert"),/Standard announcement/);
  assert.match(await member.textContent("#mail-alert"),/기본 공지/);
  for (const p of [guest,visitor]) assert.ok(await p.isHidden("#lobby-notice"));
  await admin.click("#mail-open");
  await admin.waitForSelector("#compose",{state:"hidden"});
  await admin.waitForSelector("#inbox-list li[data-announcement]");
  await member.click("#mail-dismiss");

  // The same announcement should still be unread on reload without a second popup.
  await member.reload();
  await member.waitForSelector("#mail-unread");
  await member.waitForSelector("#lobby-notice");
  assert.equal(await member.textContent("#lobby-notice-text"),text);
  await member.click("#lobby-notice");
  assert.equal(await member.textContent("#guest-announcement-text"),text);
  await member.keyboard.press("Escape");
  assert.equal(await member.textContent("#mail-unread"),"1");
  assert.ok(await member.isHidden("#mail-alert"));
  await member.click("#mail");
  await member.waitForSelector("#inbox-list li:first-child[data-announcement]");
  assert.equal(await member.locator("#inbox-list li[data-announcement]").count(),1);
  assert.equal(await member.textContent("#inbox-list li:first-child .mail-body"),text);
  await member.waitForSelector("#mail-unread",{state:"hidden"});
  await audit(member,"announcement in inbox");
  await member.keyboard.press("Escape");
  assert.ok(await member.isHidden("#mail-alert"));
  console.log("PASS broadcast confirmation, sender and recipient alerts, private default and read state");

  // Only explicitly shared announcements reach guests, including visitors
  // who have not chosen a nickname. Guests can read the full text in place.
  const shared = "게스트도 환영합니다!\n<b>대회 안내</b>를 확인하세요.";
  await admin.click("#message-compose");
  await admin.check("#message-all");
  await admin.check("#message-guests");
  await admin.check("#message-private");
  assert.ok(await admin.isDisabled("#message-guests") && !await admin.isChecked("#message-guests"));
  await admin.check("#message-all");
  await admin.check("#message-guests");
  await admin.fill("#message-text",shared);
  await fits(admin);
  await audit(admin,"include active guests");
  await admin.click("#message-send");
  assert.match(await admin.textContent("#confirm-text"),/active guests/i);
  await Promise.all([notificationAck(admin),notificationAck(member),admin.click("#confirm-submit")]);
  assert.deepEqual(sends,[{text},{text:shared,includeGuests:true}]);
  await admin.waitForSelector("#message-status:not(:empty)");
  await admin.click("#mail-dismiss");
  assert.ok(await admin.isChecked("#message-private") && !await admin.isChecked("#message-guests"));
  for (const p of [visitor,guest,member]) {
    await p.waitForSelector("#mail-alert[data-announcement]");
    assert.equal(await p.textContent("#mail-alert .mail-body"),shared);
    await p.waitForFunction(value=>document.getElementById("lobby-notice-text").textContent===value,shared);
    assert.equal(await p.locator("#lobby-notice-text b").count(),0);
  }
  await member.click("#mail-dismiss");
  await visitor.click("#mail-open");
  await visitor.waitForSelector("#guest-announcement");
  assert.equal(await visitor.textContent("#guest-announcement-text"),shared);
  assert.equal(await visitor.locator("#guest-announcement-text b").count(),0);
  await fits(visitor);
  await audit(visitor,"guest announcement");
  await Promise.all([visitor,guest].map(async p=>{
    assert.ok(await p.isHidden("#mail"));
    await reloadGuest(p);
    assert.ok(await p.isHidden("#mail-alert") && await p.isHidden("#guest-announcement"));
    assert.ok(await p.isHidden("#lobby-notice"));
    await p.context().close();
  }));
  console.log("PASS optional live guest announcements, full plain text and no guest replay");

  await admin.check("#message-live");
  assert.ok(await admin.isVisible("#message-live-note"));
  assert.ok(!await admin.isChecked("#message-guests"));
  assert.equal(await admin.getAttribute("#message-deadline","type"),"datetime-local");
  assert.ok(await admin.isVisible("#message-deadline") && await admin.isEnabled("#message-deadline"));
  assert.equal(await admin.inputValue("#message-deadline"),"");
  const live = "지금 접속한 분들께만 보내는 공지입니다.\n" + "한".repeat(350);
  await admin.fill("#message-text",live);
  await fits(admin);
  await audit(admin,"compose live announcement");
  await admin.click("#message-send");
  assert.match(await admin.textContent("#confirm-text"),/offline/i);
  await Promise.all([notificationAck(admin),notificationAck(member),admin.click("#confirm-submit")]);
  await admin.waitForSelector("#message-status:not(:empty)");
  assert.deepEqual(sends.at(-1),{text:live,live:true});
  assert.ok(await admin.isChecked("#message-private"));
  for (const p of [admin,member]) {
    await p.waitForSelector("#mail-alert[data-live]");
    await p.click("#mail-dismiss");
  }
  await member.waitForSelector("#lobby-notice[data-live]");
  await fits(member);
  assert.equal(await member.textContent("#lobby-notice-kind"),"실시간 공지");
  await audit(member,"latest live announcement in lobby");
  await member.click("#lobby-notice");
  await member.waitForSelector("#guest-announcement[open]");
  assert.equal(await member.textContent("#guest-announcement-text"),live);
  await fits(member);
  await member.keyboard.press("Escape");
  await member.reload();
  await member.waitForSelector("#lobby-notice[data-live]");
  assert.ok(await member.isHidden("#mail-alert"));
  assert.equal(await member.textContent("#lobby-notice-text"),live);
  console.log("PASS live announcements in the lobby, no read side effects or popup replay");

  // Leave the site but keep the member cookie. Both this member and a new
  // guest should receive a timed announcement on arrival before the deadline.
  const timed = "지금부터 대회 참가 신청을 받습니다.";
  await admin.check("#message-live");
  await admin.check("#message-guests");
  await admin.fill("#message-text",timed);
  await admin.fill("#message-deadline","2020-01-01T12:00");
  assert.ok(await admin.isDisabled("#message-send"));
  await admin.waitForSelector("#message-error:not(:empty)");
  // The admin browser is in Seoul even if the test machine runs on UTC.
  const deliveryUntil = (Math.floor(Date.now()/60000)+10)*60000;
  const localTime = new Date(deliveryUntil+9*3600000).toISOString().slice(0,16);
  await admin.fill("#message-deadline",localTime);
  assert.ok(await admin.isEnabled("#message-send"));
  await fits(admin);
  await audit(admin,"live announcement with a deadline");
  await member.goto("about:blank");
  await admin.click("#message-send");
  await Promise.all([notificationAck(admin),admin.click("#confirm-submit")]);
  await admin.waitForSelector("#message-status:not(:empty)");
  assert.deepEqual(sends.at(-1),{text:timed,live:true,includeGuests:true,deliveryUntil});
  assert.ok(await admin.isHidden("#message-deadline") && await admin.isDisabled("#message-deadline"));
  assert.equal(await admin.inputValue("#message-deadline"),"");
  await admin.click("#mail-dismiss");
  const [lateGuest] = await Promise.all([
    open(browser,secondBase,true),notificationAck(member),member.goto(secondBase)
  ]);
  await Promise.all([member,lateGuest].map(async p=>{
    await p.waitForSelector("#mail-alert[data-live]");
    assert.equal(await p.textContent("#mail-alert .mail-body"),timed);
    await p.click("#mail-dismiss");
    await p.reload();
    await p.waitForSelector("#lobby-notice[data-live]");
    assert.equal(await p.textContent("#lobby-notice-text"),timed);
    assert.ok(await p.isHidden("#mail-alert"));
  }));
  await member.click("#mail");
  await member.waitForSelector("#inbox-list li[data-live]");
  assert.equal(await member.locator("#inbox-list li[data-live]").filter({hasText:timed}).count(),1);
  // The same timed post must appear and leave the lobby on both clocks.
  for (const shift of [-86400000,86400000]) {
    const guest = await preparePage(browser,secondBase,true);
    await guest.clock.install({time:new Date(Date.now()+shift)});
    await guest.goto(secondBase);
    await guest.waitForSelector("#mail-alert[data-live]");
    assert.equal(await guest.textContent("#lobby-notice-text"),timed);
    await guest.clock.fastForward(11*60000);
    await guest.waitForSelector("#lobby-notice[data-live]",{state:"hidden"});
    await guest.context().close();
  }
  console.log("PASS live deadline validation, late arrivals, one alert and persistent lobby notice");

  // The same broadcast has different inbox IDs for its author and recipient.
  // Deleting it must remove just that publication on every connected page.
  const privateMail = member.locator("#inbox-list li:not([data-announcement]) .mail-body");
  const keep = await privateMail.allTextContents();
  assert.equal(keep.length,giftBatch.length+2);
  assert.ok(await member.isHidden("#manage-announcements"));
  assert.equal(await member.locator("#inbox-list .announcement-delete").count(),0);
  await lateGuest.click("#lobby-notice");
  await lateGuest.waitForSelector("#guest-announcement[open]");
  await admin.keyboard.press("Escape"); // Close the composer and refresh the inbox.
  const row = (p,list,body) => p.locator(list+" li[data-announcement]").filter({hasText:body});
  const timedRow = row(admin,"#inbox-list",timed);
  await timedRow.locator(".announcement-delete").click();
  assert.ok((await admin.textContent("#confirm-text")).includes(timed));
  await audit(admin,"confirm announcement deletion");
  await admin.click('#confirm [value="cancel"]');
  assert.ok(await timedRow.isVisible() && await lateGuest.isVisible("#guest-announcement"));

  let lookups = 0;
  const countLookups = request => {
    if (request.url().endsWith("/api/announcements/latest")) lookups++;
  };
  member.on("request",countLookups);
  async function remove(list,body) {
    const target = row(admin,list,body);
    const key = await target.getAttribute("data-key");
    assert.ok(key);
    await target.locator(".announcement-delete").click();
    const [response] = await Promise.all([
      admin.waitForResponse("**/api/announcements/delete"),admin.click("#confirm-submit")
    ]);
    assert.equal(response.status(),200);
    assert.deepEqual(response.request().postDataJSON(),{key});
    await target.waitFor({state:"detached"});
    await row(member,"#inbox-list",body).waitFor({state:"detached"});
  }
  await remove("#inbox-list",timed);
  await lateGuest.waitForSelector("#guest-announcement",{state:"hidden"});
  await lateGuest.waitForSelector("#lobby-notice",{state:"hidden"});
  await reloadGuest(lateGuest);
  assert.ok(await lateGuest.isHidden("#mail-alert") && await lateGuest.isHidden("#lobby-notice"));
  await lateGuest.context().close();
  for (const p of [admin,member]) {
    await p.waitForFunction(value=>document.getElementById("lobby-notice-text").textContent===value,live);
    assert.ok(await p.isHidden("#mail-alert"));
  }
  assert.equal(lookups,0,"the visible inbox already contained the fallback");
  await admin.click("#manage-announcements");
  await admin.waitForSelector("#announcements-list .announcement-delete");
  assert.equal(await admin.locator("#announcements-list li").count(),3);
  await fits(admin);
  await audit(admin,"manage announcements on a narrow screen");
  for (const [body,previous] of [[live,shared],[shared,text],[text,""]]) {
    // Exercise a legacy response, a post outside the inbox, then an
    // explicit empty lobby. Only the first two need a separate lookup.
    if (previous) await member.route("**/api/inbox",async route=>{
      const response = await route.fetch();
      const headers = response.headers();
      assert.match(headers["x-mms-lobby-post"],/^[1-9]\d*$/);
      if (body === live) delete headers["x-mms-lobby-post"];
      else headers["x-mms-lobby-post"] = "99999";
      await route.fulfill({response,headers});
    },{times:1});
    const before = lookups;
    await remove("#announcements-list",body);
    await member.waitForFunction(value=>document.getElementById("lobby-notice-text").textContent===value,previous);
    assert.equal(lookups-before,previous ? 1 : 0);
  }
  member.off("request",countLookups);
  await admin.waitForSelector("#announcements-empty");
  await admin.keyboard.press("Escape");
  await admin.waitForSelector("#inbox-empty");
  await admin.keyboard.press("Escape");
  await admin.waitForSelector("#inbox",{state:"hidden"});
  await member.reload();
  await member.click("#mail");
  await member.waitForSelector("#inbox-list li");
  assert.equal(await member.locator("#inbox-list li[data-announcement]").count(),0);
  assert.deepEqual(await privateMail.allTextContents(),keep);
  assert.ok(await member.isHidden("#lobby-notice") && await member.isHidden("#mail-alert"));
  await member.keyboard.press("Escape");
  console.log("PASS admin deletion, guest dialog dismissal, lobby fallback and private mail retention");
}

// Isolate the admin scenarios so earlier signups and settings changes on
// loopback do not consume their per-IP quota, or receive test broadcasts.
async function adminGifts(browser) {
  const base = await startServer(undefined,true,"","gifts");
  const secondBase = emulator ? await startServer(undefined,true,"","gifts") : base;
  const admin = await open(browser,base,true,"en-US","Asia/Seoul");
  const member = await open(browser,secondBase,true);
  for (const p of [admin,member]) await p.setViewportSize({width:320,height:700});
  assert.ok(await member.isHidden("#mail"));
  await login(member,true,"gift-password");
  const name = await member.textContent("#account-label");
  const {accountId:memberID,coins} = await (await member.request.get(secondBase+"/api/profile")).json();
  assert.equal(coins,10);
  await admin.click("#account");
  await admin.fill("#name","OldPlayer");
  await admin.fill("#password","legacy-cat-secret");
  await admin.click("#auth-submit");
  await admin.waitForSelector("#auth",{state:"hidden"});
  await admin.click("#account");
  await admin.waitForSelector("#account-id");
  const id = await admin.inputValue("#account-id");
  assert.match(id,/^[A-Za-z0-9_-]{16,128}$/);
  assert.ok(await admin.isHidden("#admin-badge"));
  await admin.click("#copy-account-id");
  await admin.waitForSelector("#copy-status");
  await admin.keyboard.press("Escape");
  await admin.tap("#customize");
  await admin.tap("[data-tab=extras]");
  assert.ok(await admin.locator("#cat-options").getByText("Back",{exact:true}).isVisible());
  assert.equal(await admin.textContent("#cat-coins:visible #coin-balance"),"10");
  // This legacy player's average exceeds 5,000 but the total is below 100,000.
  assert.equal(await admin.locator('.decoration-card[aria-disabled="true"]').count(),5);
  assert.match(await admin.textContent(".decoration-heading"),/26,750\.6 total pts/);
  for (const [id,score] of wingThresholds) {
    assert.equal(await admin.textContent(".decoration-card[data-decoration="+id+"] small"),score+" total pts");
  }
  assert.ok(await admin.isDisabled(".decoration-card[data-decoration=admin]"));
  assert.ok(await admin.isDisabled(".decoration-card[data-decoration=early]"));
  assert.ok(await admin.locator("#cat-menu").evaluate(el=>el.scrollWidth<=el.clientWidth));
  await audit(admin,"back accessories on a narrow screen");
  await admin.locator(".decoration-card[data-decoration=angel]").scrollIntoViewIfNeeded();
  await admin.tap(".decoration-card[data-decoration=angel]",{force:true});
  await admin.waitForSelector("#cat-hint");
  assert.match(await admin.textContent("#cat-hint"),/1,000,000/);
  assert.doesNotMatch(await admin.textContent("#cat-hint"),/[가-힣]|undefined/);
  assert.equal(await admin.getAttribute("#cat-preview canvas","data-decoration"),"");
  await catDialogFits(admin,"#customizer");
  const sprites = new Set(await admin.locator(".decoration-card:is([data-decoration=robot],[data-decoration=demon],[data-decoration=angel]) canvas")
    .evaluateAll(items=>items.map(canvas=>canvas.toDataURL())));
  assert.equal(sprites.size,3,"wings should have distinct artwork");
  await admin.tap("[data-tab=looks]");
  await admin.keyboard.press("Escape");

  // Restart on the same origin to keep both cookies and the existing database.
  const child = servers.get(base);
  const exited = once(child,"exit");
  child.kill("SIGTERM");
  await exited;
  await startServer(base,true,id,"gifts");
  await admin.reload();
  await admin.waitForSelector('#cat-badge [data-decoration=""]');
  await admin.click("#account");
  await admin.waitForSelector("#admin-badge");
  assert.equal(await admin.inputValue("#account-id"),id);
  await fits(admin);
  await audit(admin,"admin account");
  await admin.keyboard.press("Escape");
  await admin.click("#customize");
  assert.equal(await admin.textContent("#cat-coins:visible #coin-balance"),"∞");
  await catDialogFits(admin,"#customizer");
  assert.equal((await (await admin.request.get(base+"/api/profile")).json()).coins,-1);
  await admin.click("#cat-shop");
  assert.equal(await admin.textContent("#shop-balance"),"∞");
  await admin.click("#shop-rewards summary");
  assert.equal(await admin.textContent("#shop-rewards summary"),"How to earn coins");
  assert.deepEqual(await admin.locator("#shop-rewards tbody tr").evaluateAll(rows=>
    rows.map(row=>Array.from(row.querySelectorAll("td"),cell=>Number(cell.textContent)))),
    [[6,3],[1,1],[2,1],[3,1],[4,2],[5,2],[6,3],[7,3],[8,4],[9,4],[10,5]]);
  await catDialogFits(admin,"#shop");
  await audit(admin,"coin rewards on a narrow screen");
  await admin.click("#shop-rewards summary");
  assert.equal(await admin.textContent("#shop-buy"),"Try on");
  await admin.click("#shop-buy");
  await admin.waitForSelector('#cat-preview [data-head="orbit"]');
  await admin.click("[data-tab=perks]");
  assert.equal(await admin.locator('.reward-progress li[data-status="admin"]').count(),18);
  assert.equal(await admin.locator(".reward-progress progress:visible, .reward-progress .item-lock").count(),0);
  await catDialogFits(admin,"#customizer");
  await audit(admin,"mobile admin perks");
  for (const [id,part] of Object.entries(specialPerks)) {
    await admin.tap("#cat-"+id);
    await admin.waitForSelector('#cat-preview [data-'+(part==="hand"?"left":part)+'="'+id+'"]');
    assert.equal(await admin.textContent("#cat-hint"),"???");
    await admin.tap("#cat-"+id);
  }
  await admin.tap("#cat-laser");
  await admin.waitForSelector('#cat-preview [data-glasses="laser"]');
  assert.equal(await admin.textContent("#cat-hint"),"???");
  await admin.click("[data-tab=face]");
  assert.ok(await admin.isChecked('#glasses [value="laser"]'));
  await admin.click("[data-tab=head]");
  await admin.check('#head input[value="trophy"]');
  await admin.click("[data-tab=extras]");
  await admin.click(".decoration-card[data-decoration=admin]");
  await admin.click("#cat-menu [data-tab=effects]");
  assert.equal(await admin.textContent("#cat-menu [data-tab=effects]"),"Effects");
  await catDialogFits(admin,"#customizer");
  await audit(admin,"mobile admin effects");
  const badge = '[data-head="trophy"][data-decoration="admin"][data-glasses="laser"]';
  for (const effect of ["cosmos","snow","cosmos"]) {
    await admin.check('#effect input[value="'+effect+'"]');
    await admin.waitForSelector('#cat-preview '+badge+'[data-effect="'+effect+'"]');
    assert.equal(await admin.isChecked('#effect input[value="cosmos"]'),effect === "cosmos");
  }
  await admin.click("#cat-save");
  await admin.waitForSelector('#cat-badge [data-head="trophy"]');
  await admin.reload();
  await admin.waitForSelector('#cat-badge '+badge+'[data-effect="cosmos"]');
  await admin.click("#customize");
  await admin.click("#cat-gifts");
  await admin.waitForSelector("#gift-form");
  assert.ok(await admin.isHidden("#received"));
  assert.equal(await admin.inputValue("#gift-part"),"coins");
  assert.equal(await admin.locator("#gift-part option").first().getAttribute("value"),"coins");
  const groups = await admin.locator("#gift-part optgroup").evaluateAll(items =>
    Object.fromEntries(items.map(group=>[group.label,Array.from(group.children,option=>option.value)])));
  assert.deepEqual(groups,{Fur:["fur","mark"],Face:["mood","glasses"],Extras:["neck","decoration"]});
  const singles = await admin.locator("#gift-part > option").evaluateAll(items =>
    Object.fromEntries(items.map(option=>[option.value,option.label])));
  assert.deepEqual(singles,{coins:"Coins",head:"Hats",effect:"Effects",hand:"Paws",palette:"Color palette"});
  for (const [part,label] of [["neck","Neckwear"],["decoration","Back"]]) {
    await admin.selectOption("#gift-part",part);
    assert.equal(await admin.textContent("#gift-part option:checked"),label);
    assert.equal(await admin.textContent("#gift-kind"),"Extras · "+label);
  }
  await admin.selectOption("#gift-part","effect");
  assert.equal(await admin.textContent("#gift-kind"),"Effects");
  for (const [value,part] of Object.entries(specialPerks)) {
    await admin.selectOption("#gift-part",part);
    await admin.selectOption("#gift-item",value);
    await admin.waitForSelector('#gift-preview [data-'+(part==="hand"?"left":part)+'="'+value+'"]');
  }
  assert.equal(await admin.locator("#gift-part option:is([value=left],[value=right],[value=hat],[value=frame],[value=lens],[value=accent])").count(),0);
  await admin.selectOption("#gift-part","palette");
  const colors = await admin.locator("#gift-item option").evaluateAll(opts=>opts.map(o=>o.value));
  assert.equal(colors.length,20);
  assert.equal(new Set(colors).size,20);
  assert.ok(!colors.includes(""));
  for (const color of ["blue","sunset","champagne"]) {
    await admin.selectOption("#gift-item",color);
    await admin.waitForSelector('#gift-preview [data-hat="'+color+'"][data-frame="'+color+'"][data-lens="'+color+'"][data-accent="'+color+'"]');
  }
  await checkRecipient(admin,"gift","MissingCat",false);
  await checkRecipient(admin,"gift",name);
  await fits(admin);
  await audit(admin,"send cat gifts");

  for (const [part,item] of giftBatch) {
    await admin.selectOption("#gift-part",part);
    if (part === "decoration") {
      assert.deepEqual(await admin.locator("#gift-item option").evaluateAll(opts=>opts.map(o=>o.value)),["robot","demon","angel","early"]);
      await member.click("#account");
      await member.click("#logout");
      await member.waitForSelector("#mail",{state:"hidden"});
    }
    await admin.selectOption("#gift-item",item);
    const sprite = '[data-'+(part==="hand" ? "left" : part)+'="'+item+'"]';
    await admin.waitForSelector("#gift-preview "+sprite);
    const target = part==="hand" ? memberID : name;
    if (part==="hand") await checkRecipient(admin,"gift",target);
    else await admin.fill("#gift-name",target);
    await admin.click("#gift-send");
    const message = await admin.textContent("#confirm-text");
    assert.ok(message.includes(target) && message.includes(await admin.textContent("#gift-title")));
    if (item === "trophy") {
      await audit(admin,"confirm cat gift");
      await admin.click('#confirm [value="cancel"]');
      await admin.waitForSelector("#gift-send:enabled");
      await member.click("#customize");
      await member.click("[data-tab=head]");
      assert.equal(await member.textContent("#cat-coins:visible #coin-balance"),"10");
      assert.ok(await member.isDisabled("#cat-trophy"));
      assert.ok(await member.isHidden("#cat-gifts"));
      await member.keyboard.press("Escape");
      await admin.click("#gift-send");
    }
    const online = part !== "decoration";
    await Promise.all([online && notificationAck(member),admin.click("#confirm-submit")]);
    await admin.waitForSelector("#gift-status:not(:empty)");
    assert.ok((await admin.textContent("#gift-status")).includes(target));
    assert.equal(await admin.textContent("#gift-lookup"),"");
    if (online) {
      await member.waitForSelector("#mail-alert "+sprite);
      await member.click("#mail-dismiss");
    }
  }
  await admin.keyboard.press("Escape");
  await admin.keyboard.press("Escape");
  await adminMail(admin,member,name,memberID);
  await announcement(admin,member,browser,secondBase);
  await openPerks(member);
  assert.match(await member.textContent("#streak-summary"),/현재 0연승 · 최고 0연승/);
  assert.match(await member.textContent("#streak-target"),/선물/);
  assert.ok(await member.isVisible('#streak-list [data-status="gift"]'));
  assert.ok(await member.isHidden("#streak-meter"));
  assert.ok(await member.isVisible('#wins-list [data-reward="wins100"][data-status="gift"]'));
  assert.equal(await member.locator("#wins-meter").evaluate(el=>el.max),200);
  await member.click("#cat-gifts");
  assert.ok(await member.isHidden("#gift-form"));
  assert.equal(await member.locator("#gift-list button").count(),giftBatch.length);
  assert.match(await member.textContent('#gift-list [data-item="decoration:early"] small'),/^액세서리 · 등 · /);
  assert.match(await member.textContent('#gift-list [data-item="effect:cosmos"] small'),/^주변 효과 · /);
  await fits(member);
  await audit(member,"received cat gifts");
  await member.click('#gift-list [data-item="head:trophy"]');
  await member.click("#cat-gifts");
  await member.click('#gift-list [data-item="hand:fish"]');
  await member.click("#cat-gifts");
  await member.click('#gift-list [data-item="effect:cosmos"]');
  assert.equal(await member.getAttribute("#cat-menu [data-tab=effects]","aria-pressed"),"true");
  assert.ok(await member.isChecked('#effect input[value="cosmos"]'));
  await member.click("#cat-gifts");
  await member.click('#gift-list [data-item="decoration:early"]');
  assert.equal(await member.getAttribute("[data-tab=extras]","aria-pressed"),"true");
  assert.equal(await member.getAttribute(".decoration-card[data-decoration=early]","aria-pressed"),"true");
  await member.click('#decoration button[data-decoration=""]');
  await member.waitForSelector('#cat-preview [data-decoration=""][data-effect="cosmos"]');
  await member.click("#cat-undo");
  await member.waitForSelector('#cat-preview [data-decoration="early"][data-effect="cosmos"]');
  await member.click("[data-tab=perks]");
  assert.ok(await member.isEnabled("#cat-wins100"));
  assert.ok(await member.isDisabled("#cat-wins200"));
  await member.click("#cat-wins100");
  const look = '[data-head="trophy"][data-left="fish"][data-neck="medal"][data-decoration="early"][data-effect="cosmos"]';
  await member.waitForSelector("#cat-preview "+look);
  await member.click("#cat-save");
  await member.waitForSelector("#cat-badge "+look);
  await member.reload();
  await member.waitForSelector("#cat-badge "+look);
  await coinShop(admin,member,name,memberID);
  await moderateChat(admin,member,name);
  await Promise.all([admin.context().close(),member.context().close()]);
  console.log("PASS admin role, gift confirmation and Cosmos alongside the admin badge and gifted wings");
}

async function unlockShopItem(member,item,price,remaining) {
  await member.click('#shop-items [data-item="'+item+'"]');
  await member.click("#shop-buy");
  assert.ok((await member.textContent("#confirm-text")).includes(remaining+"코인"));
  const [response] = await Promise.all([member.waitForResponse("**/api/shop/buy"), member.click("#confirm-submit")]);
  assert.equal(response.status(),200);
  assert.deepEqual(response.request().postDataJSON(),{item,expectedPrice:price});
  await member.waitForSelector("#shop",{state:"hidden"});
  assert.equal(await member.textContent("#coin-balance"),String(remaining));
  assert.match(await member.textContent("#cat-save-info"),/해금 완료/);
  if (item.startsWith("effect:")) {
    assert.equal(await member.getAttribute("#cat-menu [data-tab=effects]","aria-pressed"),"true");
    assert.ok(await member.isChecked('#effect input[value="'+item.split(":")[1]+'"]'));
  }
}

async function coinShop(admin,member,name,memberID) {
  const choose = item => member.click('#shop-items [data-item="'+item+'"]');
  async function sendCoins(amount) {
    await admin.fill("#gift-name",memberID);
    await admin.fill("#gift-amount",String(amount));
    await audit(admin,"coin gift");
    await admin.click("#gift-send");
    assert.ok((await admin.textContent("#confirm-text")).includes(amount.toLocaleString("en")+" coins"));
    await Promise.all([notificationAck(member),admin.click("#confirm-submit")]);
    await admin.waitForSelector("#gift-status:not(:empty)");
    await member.waitForSelector('#mail-alert[data-coins="'+amount+'"]');
    await member.click("#mail-dismiss");
    await member.waitForSelector("#shop-buy:enabled");
  }
  // Spend the signup grant exactly, then verify that opening the shop again
  // does not top up an empty wallet.
  await member.click("#open-shop");
  await member.click('[data-filter="mark"]');
  await unlockShopItem(member,"mark:paw",10,0);
  await member.click("#cat-save");
  await member.waitForSelector('#cat-badge [data-mark="paw"]');
  await member.click("#open-shop");
  await catDialogFits(member,"#shop");
  await audit(member,"mobile coin shop");
  assert.equal(await member.textContent("#shop-balance"),"0");
  assert.ok(await member.isDisabled("#shop-buy"));
  await admin.click("#customize");
  await admin.click("#cat-gifts");
  await admin.selectOption("#gift-part","coins");
  await admin.fill("#gift-name",memberID);
  await admin.fill("#gift-amount","0");
  await admin.click("#gift-send");
  assert.ok(await admin.isHidden("#confirm"));
  await sendCoins(100);
  assert.equal(await member.locator("#shop-items button").count(),20);
  await choose("effect:eclipse");
  assert.ok(await member.isDisabled("#shop-buy"));
  assert.match(await member.textContent("#shop-hint"),/300/);
  for (const item of ["head:orbit","neck:prism","effect:aurora","head:dragon","glasses:neon",
    "neck:compass","hand:wyvern","effect:meteors","effect:eclipse","hand:phoenix"]) {
    await choose(item);
    const frame = await member.locator("#shop-preview canvas[data-motion]").evaluate(canvas=>canvas.toDataURL());
    await member.waitForFunction(before=>document.querySelector("#shop-preview canvas").toDataURL()!==before,frame);
  }
  await member.click("#shop-buy");
  await member.click('#confirm [value="cancel"]');
  assert.equal(await member.textContent("#shop-balance"),"100");
  await unlockShopItem(member,"head:orbit",40,60);
  await member.waitForSelector('#customizer[open] #cat-preview [data-head="orbit"]');
  await member.keyboard.press("Escape"); // Discard the look but keep the purchase.
  await member.click("#customize");
  await member.waitForSelector('#cat-preview [data-head="trophy"]');
  await member.keyboard.press("Escape");
  await member.click("#open-shop");
  await choose("head:orbit");
  assert.equal(await member.textContent("#shop-buy"),"입어 보기");
  await member.click("#shop-buy");
  await member.waitForSelector('#customizer[open] #cat-preview [data-head="orbit"]');
  assert.equal(await member.textContent("#coin-balance:visible"),"60");
  await member.click("#cat-shop");
  await unlockShopItem(member,"effect:aurora",50,10);
  await member.click("#cat-shop");
  await choose("hand:phoenix");
  assert.ok(await member.isDisabled("#shop-buy"));
  assert.match(await member.textContent("#shop-hint"),/20/);

  await sendCoins(40);
  assert.equal(await member.textContent("#shop-balance"),"50");
  await unlockShopItem(member,"hand:phoenix",30,20);
  await member.waitForSelector('#cat-preview [data-left="fish"][data-right="phoenix"]');
  await member.click("#left-hand");
  await member.check('#left [value="phoenix"]');
  await member.click("#cat-shop");
  await unlockShopItem(member,"neck:prism",20,0);
  await member.click("#cat-save");
  const all = '[data-mark="paw"][data-head="orbit"][data-neck="prism"][data-effect="aurora"][data-left="phoenix"][data-right="phoenix"]';
  await member.waitForSelector("#cat-badge "+all);
  await member.reload();
  await member.waitForSelector("#cat-badge "+all);
  await member.click("#mail");
  await member.waitForSelector('#inbox-list li[data-coins="40"]');
  await member.keyboard.press("Escape");

  // A gift should also unlock a card in an already-open wardrobe.
  await member.click("#customize");
  await member.click("[data-tab=extras]");
  assert.ok(await member.isDisabled(".decoration-card[data-decoration=angel]"));
  await admin.selectOption("#gift-part","decoration");
  await admin.selectOption("#gift-item","angel");
  await checkRecipient(admin,"gift",name);
  await admin.click("#gift-send");
  await Promise.all([notificationAck(member),admin.click("#confirm-submit")]);
  await member.waitForSelector('#mail-alert [data-decoration="angel"]');
  await member.click("#mail-dismiss");
  await member.waitForSelector('.decoration-card[data-decoration=angel]:not([aria-disabled="true"])');
  await admin.selectOption("#gift-part","head");
  await admin.selectOption("#gift-item","");
  await checkRecipient(admin,"gift",name);
  await admin.click("#gift-send");
  const [gift] = await Promise.all([
    admin.waitForResponse("**/api/auth/gift"),notificationAck(member),admin.click("#confirm-submit")
  ]);
  assert.equal(gift.request().postDataJSON().item,"head:default");
  await member.waitForSelector('#mail-alert[data-item="head:default"]');
  assert.match(await member.textContent("#mail-alert"),/광부 헬멧/);
  await member.click("#mail-dismiss");
  await admin.selectOption("#gift-part","palette");
  for (const [color,title] of [["blue","파랑"],["midnight","한밤중"]]) {
    await admin.selectOption("#gift-item",color);
    await admin.fill("#gift-name",name);
    await admin.click("#gift-send");
    await Promise.all([notificationAck(member),admin.click("#confirm-submit")]);
    await member.waitForSelector('#mail-alert[data-item="palette:'+color+'"]');
    assert.ok((await member.textContent("#mail-alert")).includes(title));
    await member.click("#mail-dismiss");
  }
  await admin.keyboard.press("Escape");
  await admin.keyboard.press("Escape");
  assert.equal(await member.textContent("#coin-balance:visible"),"0");
  await member.click("#cat-gifts");
  await member.click('#gift-list [data-item="head:default"]');
  await member.waitForSelector('#cat-preview [data-head=""]');
  await member.click("#cat-undo");
  await member.click("#cat-gifts");
  await member.click('#gift-list [data-item="palette:midnight"]');
  const colored = all+'[data-hat="midnight"][data-frame="midnight"][data-accent="midnight"]';
  await member.waitForSelector("#cat-preview "+colored+'[data-lens="midnight"]');
  await member.click("[data-tab=face]");
  await member.check('#lens [value="blue"]');
  await member.waitForSelector("#cat-preview "+colored+'[data-lens="blue"]');
  await member.click("[data-tab=extras]");
  assert.match(await member.textContent(".decoration-card[data-decoration=angel] small"),/영구 소장/);
  await member.click(".decoration-card[data-decoration=angel]");
  await member.click("#cat-save");
  await member.waitForSelector("#cat-badge "+colored+'[data-lens="blue"][data-decoration="angel"]');
  await openPerks(member);
  await member.waitForSelector('#wings-list [data-wing="angel"][data-status="gift"]');
  assert.equal(await member.locator('#wings-list li[data-status="locked"]').count(),2);
  assert.ok(await member.isDisabled("#cat-dollar"));
  await member.keyboard.press("Escape");
  await admin.click("#customize");
  await admin.click("#cat-gifts");
  await member.click("#open-shop");
  await sendCoins(1000);
  assert.ok(await member.isHidden("#perk-notice"),"a shop visit consumed the lobby notice");
  await member.click('[data-filter="mark"]');
  await unlockShopItem(member,"mark:cherry",10,990);
  await member.click("[data-tab=perks]");
  assert.match(await member.textContent("#cat-dollar small"),/1,000/);
  const receipt = member.waitForResponse("**/api/perks/ack");
  await member.click("#cat-save");
  await member.waitForSelector('#perk-unlocks [data-perk="dollar"]');
  assert.equal(await member.locator("#perk-unlocks button").count(),1);
  assert.match(await member.textContent("#perk-unlocks .unlock-condition"),/1,000/);
  assert.ok((await receipt).ok());
  await openPerks(member);
  await member.click("#cat-dollar");
  await claimAchievement(member,"dollar",995);
  assert.equal(await member.locator("#achievement-list li").count(),1,"gifts alone counted as achievements");
  await member.keyboard.press("Escape");
  await member.click("#cat-dollar");
  await member.click("[data-tab=face]");
  assert.ok(await member.isChecked('#glasses [value="dollar"]'));
  await member.click("#cat-save");
  await member.waitForSelector('#cat-badge [data-glasses="dollar"]');
  await member.reload();
  await member.waitForSelector('#cat-badge [data-glasses="dollar"]');
  assert.ok(await member.isHidden("#perk-notice"));
  await member.click("#open-shop");
  await unlockShopItem(member,"effect:eclipse",400,595);
  await member.click("#cat-shop");
  await unlockShopItem(member,"glasses:neon",125,470);
  await member.click("#cat-save");
  const equipped = '#cat-badge [data-effect="eclipse"][data-glasses="neon"]';
  await member.waitForSelector(equipped);
  await member.reload();
  await member.waitForSelector(equipped);
  await member.click("#open-shop");
  assert.equal(await member.textContent("#shop[open] #shop-balance:visible"),"470");
  await choose("effect:eclipse");
  assert.equal(await member.textContent("#shop-buy"),"입어 보기");
  await member.keyboard.press("Escape");
  await admin.keyboard.press("Escape");
  await admin.keyboard.press("Escape");
  console.log("PASS animated coin shop, permanent unlocks, live coin gifts, shared paws and gifted score wings");
}

// Install observers before the first visit. Reloading a running lobby can
// match an old poll whose body is cancelled when the document is replaced.
// Wait for the page to decode each reply before moving its clock again.
async function notificationSteps(p) {
  await p.addInitScript(()=>{
    const json = Response.prototype.json;
    window.decodedChecks = 0;
    Response.prototype.json = async function(...args) {
      const value = await json.apply(this,args);
      if (this.url === location.origin+"/api/notifications") window.decodedChecks++;
      return value;
    };
  });
  let expected = 0;
  return async action=>{
    const [reply] = await Promise.all([p.waitForResponse("**/api/notifications"),action()]);
    assert.ok(reply.ok());
    assert.equal(reply.headers()["content-type"],"application/json; charset=utf-8");
    await p.waitForFunction(n=>window.decodedChecks===n,++expected,{polling:10});
    return reply.headers();
  };
}

// Verify browser behavior against the real server. No account data or
// cursor values leave the page.
async function notificationSchedule(browser,base) {
  const p = await preparePage(browser,base,true);
  await p.clock.install();
  await p.addInitScript(()=>{
    const real = window.fetch;
    window.checks = [];
    window.longRequests = 0;
    window.fetch = function(url,init) {
      if (String(url).endsWith("/events")) window.longRequests++;
      if (url==="/api/notifications") {
        const body = JSON.parse(init.body);
        window.checks.push({view:body.view,continuation:!!body.cursor});
      }
      return real.call(this,url,init);
    };
  });
  const checks = ()=>p.evaluate(()=>window.checks);
  const step = await notificationSteps(p);
  await step(()=>p.goto(base));
  await step(()=>p.clock.fastForward(4500));
  assert.deepEqual(await checks(),[{view:"visitor",continuation:false},{view:"visitor",continuation:true}]);
  await step(()=>p.clock.fastForward(121000));
  await p.clock.fastForward(8000);
  assert.equal((await checks()).length,3,"inactive page continued checking at full speed");
  await step(()=>p.clock.fastForward(7500));
  await step(()=>p.keyboard.press("Shift"));
  await setVisible(p,false);
  await p.clock.fastForward(180000);
  assert.equal((await checks()).length,5,"hidden page still polling");
  await step(()=>setVisible(p,true));
  assert.deepEqual((await checks()).at(-1),{view:"visitor",continuation:false});
  await step(()=>p.clock.fastForward(4500));
  assert.equal((await checks()).length,7);
  assert.equal(await p.evaluate(()=>window.longRequests),0,"lobby opened a streaming request");
  await p.context().close();
  console.log("PASS finite notification checks, idle backoff, hidden pause and fresh foreground cursor");
}

async function idlePresence(browser,base) {
  const p = await preparePage(browser,base,true);
  const at = Date.now();
  await p.clock.install({time:new Date(at)});
  await p.clock.pauseAt(new Date(at+5000));
  let direct = 0, merged = 0;
  p.on("request",request=>{
    if (request.url() === base+"/api/presence") direct++;
    if (request.url() === base+"/api/notifications" && request.headers()["x-mms-presence"] === "1") merged++;
  });
  const step = await notificationSteps(p);
  await step(()=>p.goto(base));
  // Let each check start 250 ms late. Once idle, two checks still suffice
  // to carry the next count, even after accumulated drift exceeds 4 seconds.
  for (let i=0;i<29;i++) await step(()=>p.clock.fastForward(4250));
  const active = merged;
  for (let i=0;i<24;i++) await step(()=>p.clock.fastForward(15250));
  assert.deepEqual([direct,merged-active],[0,12],"idle heartbeat drifted off the notification schedule");
  await step(()=>p.keyboard.press("Shift"));
  for (let i=0;i<8;i++) await step(()=>p.clock.fastForward(4000));
  assert.deepEqual([direct,merged-active],[0,13],"an active tab kept the idle cadence");
  await p.context().close();
  console.log("PASS idle counts remain paired with delayed notification checks and wake on input");
}

async function notificationPresence(browser,base) {
  const p = await preparePage(browser,base,true);
  const at = Date.now();
  await p.clock.install({time:new Date(at)});
  await p.clock.pauseAt(new Date(at+5000));
  let direct = 0, merged = 0, oldServer = false;
  p.on("request",request=>{
    if (request.url() === base+"/api/presence") direct++;
  });
  await p.route("**/api/notifications",route=>{
    const headers = route.request().headers();
    if (headers["x-mms-presence"] === "1") {
      merged++;
      // Reproduce an older revision which accepts the same JSON but
      // knows nothing about the presence hint.
      if (oldServer) delete headers["x-mms-presence"];
    }
    return route.continue({headers});
  });
  const step = await notificationSteps(p);
  const first = await step(()=>p.goto(base));
  assert.match(first["x-mms-online"],/^[1-9][0-9]*$/);
  await p.waitForSelector("#online");
  assert.deepEqual([direct,merged],[0,1],"first visit sent two heartbeats");
  let headers;
  for (let i=0;i<8;i++) headers = await step(()=>p.clock.fastForward(4000));
  assert.match(headers["x-mms-online"],/^[1-9][0-9]*$/);
  assert.ok(headers["x-mms-client-version"]);
  assert.deepEqual([direct,merged],[0,2],"separate heartbeat sent alongside a scheduled check");
  oldServer = true;
  for (let i=0;i<6;i++) await step(()=>p.clock.fastForward(4000));
  const [fallback] = await Promise.all([p.waitForResponse("**/api/presence"),step(()=>p.clock.fastForward(4000))]);
  assert.ok(fallback.ok());
  assert.deepEqual([direct,merged],[1,3],"missing fallback when the hint is ignored");
  oldServer = false;
  await setVisible(p,false);
  await p.clock.fastForward(120000);
  assert.deepEqual([direct,merged],[1,3],"heartbeat in a hidden tab");
  const back = await step(()=>setVisible(p,true));
  assert.match(back["x-mms-online"],/^[1-9][0-9]*$/);
  await p.clock.fastForward(1500);
  assert.deepEqual([direct,merged],[1,4],"duplicate count on returning to the tab");
  // A slow notification check must not mask a newer standalone count.
  await setVisible(p,false);
  let release;
  const held = new Promise(resolve=>{ release = resolve; });
  await p.route("**/api/notifications",async route=>{
    const response = await route.fetch();
    await held;
    await route.fulfill({response,headers:{...response.headers(),"x-mms-online":"9099"}});
  },{times:1});
  const sent = p.waitForRequest("**/api/notifications");
  const delayed = step(()=>setVisible(p,true));
  await sent;
  const [independent] = await Promise.all([p.waitForResponse("**/api/presence"),p.clock.fastForward(1100)]);
  assert.ok(independent.ok());
  release();
  await delayed;
  await p.clock.fastForward(1500);
  assert.equal(direct,2);
  assert.doesNotMatch(await p.innerText("#online-count"),/9,?099/);

  // A page can leave before visibilitychange. A canceled notification
  // must not start a standalone request after pagehide. If a fallback
  // already started, hiding the tab must cancel it as well.
  await setVisible(p,false);
  await p.evaluate(()=>{
    const real = window.fetch;
    window.heldCounts = [];
    window.releaseCounts = () => { window.fetch = real; };
    window.fetch = function(url,options) {
      if (url === "/api/notifications" || url === "/api/presence") {
        const {signal} = options;
        window.heldCounts.push({url,signal});
        return new Promise((_,reject)=>signal.addEventListener("abort",()=>reject(signal.reason),{once:true}));
      }
      return real.call(this,url,options);
    };
  });
  const heldCounts = ()=>p.evaluate(()=>window.heldCounts.map(({url,signal})=>[url,signal.aborted]));
  await setVisible(p,true);
  await p.waitForFunction(()=>window.heldCounts.length===1,null,{polling:10});
  await p.evaluate(()=>window.dispatchEvent(new PageTransitionEvent("pagehide",{persisted:true})));
  await p.clock.fastForward(1500);
  assert.deepEqual(await heldCounts(),[["/api/notifications",true]]);
  await p.evaluate(()=>window.dispatchEvent(new PageTransitionEvent("pageshow",{persisted:true})));
  await p.waitForFunction(()=>window.heldCounts.length===2,null,{polling:10});
  await p.clock.fastForward(1100);
  await setVisible(p,false);
  assert.deepEqual((await heldCounts()).slice(1),[["/api/notifications",true],["/api/presence",true]]);
  await p.evaluate(()=>window.releaseCounts());
  const resumed = await step(()=>setVisible(p,true));
  assert.ok(resumed["x-mms-online"]);
  await p.context().close();
  console.log("PASS scheduled presence coalescing and older server fallback");
}

// The browser applies Set-Cookie before JavaScript finishes reading the
// response. Force a scheduled poll and a session refresh into this gap.
async function slowGuestLogin(browser,base) {
  const p = await preparePage(browser,base,true);
  await p.clock.install();
  const step = await notificationSteps(p);
  await step(()=>p.goto(base));
  await p.evaluate(()=>{
    const json = Response.prototype.json, fetch = window.fetch;
    window.staleRequests = [];
    window.fetch = async function(url,options) {
      // Also let a check started before sign-in report the old session
      // as revoked while the sign-in response is still pending.
      if (url==="/api/auth/session" && !window.releaseCheck) {
        await new Promise(resolve=>{window.releaseCheck=resolve;});
        return new Response(JSON.stringify({code:"session"}),{status:401});
      }
      if (window.releaseGuest && (url==="/api/notifications" || url==="/api/auth/session")) {
        window.staleRequests.push(url);
      }
      return fetch.call(this,url,options);
    };
    Response.prototype.json = async function(...args) {
      const value = await json.apply(this,args);
      if (this.url.endsWith("/api/auth/guest")) {
        await new Promise(resolve=>{window.releaseGuest=resolve;});
        window.releaseGuest = null;
      }
      return value;
    };
    window.addEventListener("mms-session-changed",()=>window.staleRequests.push("invalidated"));
    window.dispatchEvent(new Event("mms-access-changed"));
  });
  await p.click("#practice");
  await p.click("#start");
  await p.waitForFunction(()=>!!window.releaseGuest);
  await p.evaluate(()=>window.releaseCheck());
  await p.clock.fastForward(4500);
  await p.evaluate(()=>window.dispatchEvent(new Event("mms-access-changed")));
  assert.deepEqual(await p.evaluate(()=>window.staleRequests),[],"sent the old marker with the new cookie");
  const next = p.waitForRequest("**/api/notifications");
  await p.evaluate(()=>window.releaseGuest());
  assert.equal((await next).postDataJSON().view,"guest");
  await p.waitForSelector("#resign");
  await resign(p);
  await p.click("#back");
  await p.waitForSelector("#lobby");
  await p.context().close();
  console.log("PASS slow guest sign-in during notification and session refresh");
}

// Advance the browser clock independently of the server. A mute can outlast
// a suspension, and old evidence must leave the DOM even before a refresh.
async function restrictionExpiry(browser,base) {
  const p = await preparePage(browser,base,true,"en-US");
  await p.clock.install();
  const context = p.context(), other = await context.newPage();
  other.setDefaultTimeout(8000);
  const started = Date.now()-3600000;
  let stage = -1;
  function restrictions() {
    const limits = {};
    if (stage===0) limits.suspendUntil = started+60000;
    if (stage===0 || stage===1) limits.muteUntil = started+120000;
    return limits;
  }
  // Both tabs see the same synthetic guest. Only the public feed owner
  // sees the initial change until it yields the Web Lock to the other tab.
  await context.route("**/api/notifications",route=>{
    const {muteUntil=0,suspendUntil=0} = restrictions();
    const same = route.request().postDataJSON().restrictions === muteUntil+":"+suspendUntil;
    return route.fulfill({json:same ? {cursor:"x".repeat(64)} : {accessChanged:true}});
  });
  await context.route("**/api/auth/session",async route => {
    const response = await route.fetch();
    const json = await response.json();
    const serverTime = started+stage*60000;
    const limits = restrictions();
    json.user = {name:"Visitor",guest:true,serverTime,...limits,restrictions:limits.muteUntil ? [
      {reviewedAt:started,sentAt:started-2000,reason:"Moderator explanation",message:"Reported text",...limits}
    ] : []};
    await route.fulfill({response,json});
  });
  const shared = ()=>p.waitForFunction(async()=>{
    const locks = await navigator.locks.query();
    return locks.pending.some(lock=>lock.name==="mms-guest-announcements");
  });
  await Promise.all([p.waitForResponse("**/api/notifications"),p.goto(base)]);
  await other.goto(base);
  await shared();
  stage = 0;
  await p.clock.fastForward(4500);
  for (const tab of [p,other]) {
    await tab.waitForSelector("#restriction[open]");
    assert.ok(await tab.isDisabled("#quick"));
  }
  const advance = async () => {
    stage++;
    const fetched = p.waitForResponse("**/api/auth/session");
    await p.clock.fastForward(61000);
    await (await fetched).finished();
  };
  await advance();
  await p.waitForSelector("#quick:enabled");
  assert.ok(await p.isDisabled("#chat-input"));
  assert.match(await p.innerText("#restriction"),/Chat temporarily muted/);
  assert.doesNotMatch(await p.innerText("#restriction"),/Suspension ends/);
  await advance();
  await p.waitForSelector("#restriction",{state:"hidden"});
  await other.waitForSelector("#restriction",{state:"hidden"});
  await shared();
  assert.ok(await p.isHidden("#restriction-banner") && await p.isEnabled("#chat-input"));
  assert.equal(await p.textContent("#restriction-details"),"");
  await p.context().close();
  console.log("PASS timed suspension, independent mute expiry and removal of private evidence");
}

async function moderateChat(admin,member,name) {
  await member.click("#account");
  await member.waitForSelector("#account-id");
  assert.ok(await member.isHidden("#open-reports"));
  await member.keyboard.press("Escape");
  await member.click("#private");
  await member.click("#create");
  await member.click("#start");
  await member.waitForSelector("#ready");
  const room = await member.textContent("#invite-code");
  async function say(p,text) {
    await p.fill("#chat-input",text);
    await p.press("#chat-input","Enter");
  }
  await say(member,"private");
  await member.waitForSelector("#chat-log .own");
  await admin.click("#private");
  await admin.click("#join");
  await admin.fill("#code",room);
  await admin.click("#join-form .primary");
  await admin.waitForSelector("#ready");
  assert.equal(await admin.locator("#chat-log > div").count(),0);
  await say(member,"example.com");
  await member.waitForSelector('#toast:has-text("링크")');
  const text = "hello <b>room</b>";
  await say(member,text);
  await admin.waitForSelector(".rival.p1 .cat-bubble");
  await say(member,text);
  await member.waitForSelector('#toast:has-text("같은 내용")');
  await admin.click("#chat-log .chat-options");
  assert.equal(await admin.textContent("#chat-original"),text);
  assert.equal(await admin.locator("#chat-original b").count(),0);
  assert.ok(await admin.isDisabled("#chat-report"));
  await admin.fill("#chat-reason","Please review <b>this</b>");
  await admin.check("#chat-also-block");
  await fits(admin);
  await audit(admin,"chat report and block");
  await admin.click("#chat-report");
  await admin.waitForSelector("#chat-options",{state:"hidden"});
  await admin.waitForSelector("#chat-empty");
  assert.equal(await admin.locator(".cat-bubble").count(),0);
  const second = "hidden while blocked";
  await say(member,second);
  await member.locator("#chat-log .own").filter({hasText:second}).waitFor();
  await say(admin,"still playing");
  await admin.waitForSelector("#chat-log .own");
  assert.equal(await admin.locator("#chat-log > div").count(),1);
  assert.equal(await admin.locator(".rival.p1 .cat-bubble").count(),0);
  await admin.click("#chat-blocks");
  await admin.waitForSelector("#blocked-players button");
  assert.equal(await admin.textContent("#blocked-players bdi"),name);
  await audit(admin,"blocked players");
  await admin.click("#blocked-players button");
  await admin.waitForSelector("#blocked-players button",{state:"hidden"});
  await admin.keyboard.press("Escape");
  await admin.waitForSelector("#chat-log .p1");
  assert.deepEqual(await admin.locator("#chat-log bdi:last-child").allTextContents(),[text,second,"still playing"]);
  assert.equal(await admin.locator(".rival.p1 .cat-bubble").count(),0);

  // File a second report after unblocking. Only the reported player's
  // visible messages may be included, even with replies interleaved.
  await admin.locator("#chat-log .p1").filter({hasText:second}).locator(".chat-options").click();
  await admin.fill("#chat-reason","Second report");
  await admin.click("#chat-report");
  await admin.waitForSelector("#chat-options",{state:"hidden"});
  await admin.click("#leave");
  await admin.waitForSelector("#lobby");
  await acceptAI(member,1);
  await admin.click("#account");
  await admin.click("#open-reports");
  await admin.waitForSelector("#report-list > button");
  const reports = admin.locator("#report-list > button");
  assert.equal(await reports.count(),2);
  await audit(admin,"pending chat reports");
  await reports.filter({hasText:"Please review"}).click();
  assert.equal(await admin.textContent("#review-target summary"),name);
  assert.equal(await admin.textContent("#review-reason"),"Please review <b>this</b>");
  assert.equal(await admin.locator("#review-chat > li").count(),1);
  assert.equal(await admin.textContent("#review-chat .reported bdi"),text);
  assert.equal(await admin.locator("#review-chat bdi b,#review-reason b").count(),0);
  await admin.check("#mute-enabled");
  await admin.fill("#mute-duration","5");
  await admin.selectOption("#mute-unit","1440");
  await admin.check("#suspend-enabled");
  await admin.fill("#suspend-duration","2");
  await admin.selectOption("#suspend-unit","60");
  const reason = "Repeated messages <b>warning</b>";
  await admin.fill("#review-action-reason",reason);
  await fits(admin);
  await audit(admin,"combined chat and account restrictions");
  async function applyRestriction(expectedReason,original) {
    await admin.click("#review-submit");
    await admin.waitForSelector("#confirm");
    assert.ok((await admin.innerText("#confirm-text")).includes(expectedReason));
    const [response] = await Promise.all([admin.waitForResponse("**/api/reports/review"),admin.click("#confirm-submit")]);
    assert.equal(response.status(),200);
    const {report} = await response.json();
    assert.equal(report.actionReason,expectedReason);
    assert.ok(!report.reason,"reporter's reason retained after review");
    await admin.waitForSelector("#review-outcome");
    assert.ok(await admin.isHidden("#review-form"));
    assert.ok(await admin.isHidden("#review-reason"));
    assert.deepEqual(await admin.locator("#review-chat bdi").allTextContents(),[original]);
    return report;
  }
  async function notice(original,explanation) {
    await member.waitForSelector("#restriction[open]");
    const content = await member.innerText("#restriction");
    assert.ok(content.includes(original) && content.includes(explanation),content);
    assert.doesNotMatch(content,/Please review|Second report|OldPlayer|still playing/);
    await fits(member);
    assert.ok(await member.locator("#restriction").evaluate(el=>el.scrollWidth<=el.clientWidth+1));
  }
  // The active match must end for this player without requiring a reload.
  await member.waitForSelector("#resign");
  const report = await applyRestriction(reason,text);
  assert.equal(report.muteUntil-report.reviewedAt,5*86400000);
  assert.equal(report.suspendUntil-report.reviewedAt,2*3600000);
  await notice(text,reason);
  await member.waitForSelector("#lobby");
  assert.ok(await member.isHidden("#room"));
  assert.ok(!(await member.innerText("#restriction")).includes(second));
  await audit(member,"temporary suspension notice");
  await member.click("#restriction-close");
  await member.click("#restriction-banner");
  await notice(text,reason);
  await member.click("#restriction-close");
  for (const id of ["quick","private","practice"]) assert.ok(await member.isDisabled("#"+id),id);
  await audit(member,"lobby during temporary suspension");
  for (const [button,panel] of [["record","overview"],["mail","inbox"],["customize","cat-preview"]]) {
    await member.click("#"+button);
    await member.waitForSelector("#"+panel);
    await member.keyboard.press("Escape");
    await member.waitForSelector("#"+panel,{state:"hidden"});
  }
  await audit(admin,"reviewed chat report");
  await admin.click("#review-back");
  await admin.click("#reports-reviewed");
  assert.equal(await reports.count(),1);
  await reports.click();
  await admin.click("#review-delete");
  await admin.click("#confirm-submit");
  await admin.waitForSelector("#report-review",{state:"hidden"});
  assert.equal(await reports.count(),0);

  // Deleting the admin copy must leave the player's notice and restrictions intact.
  await member.click("#account");
  await member.click("#logout");
  await member.waitForSelector("#profile",{state:"hidden"});
  await login(member,false,"gift-password");
  await notice(text,reason);
  await member.click("#restriction-close");
  assert.ok(await member.isDisabled("#practice"));
  await member.click("#account");
  await member.click("#logout");
  await member.waitForSelector("#profile",{state:"hidden"});

  await admin.click("#reports-pending");
  await reports.click();
  assert.deepEqual(await admin.locator("#review-chat bdi").allTextContents(),[text,second]);
  assert.equal(await admin.textContent("#review-chat .reported bdi"),second);
  await admin.check("#suspend-enabled");
  await admin.check("#suspend-permanent");
  assert.ok(await admin.isDisabled("#suspend-duration"));
  const permanentReason = "Repeat violation";
  await admin.fill("#review-action-reason",permanentReason);
  const permanent = await applyRestriction(permanentReason,second);
  assert.equal(permanent.suspendUntil,253402300799999);
  await member.click("#account");
  await verify(member);
  await notice(second,permanentReason);
  assert.ok(await member.isHidden("#restriction-close"));
  await member.keyboard.press("Escape");
  assert.ok(await member.isVisible("#restriction:modal"));
  await audit(member,"permanently suspended member");
  const [session] = await Promise.all([member.waitForResponse("**/api/auth/session"),member.reload()]);
  const {user} = await session.json();
  assert.ok(user.permanent && user.suspendUntil === permanent.suspendUntil);
  await notice(second,permanentReason);
  assert.ok(await member.isVisible("#restriction:modal"));

  // The mute remains manageable even after its original report was deleted.
  assert.ok(await admin.isVisible("#review-active"));
  await admin.click("#review-back");
  await admin.click("#reports-active");
  const active = admin.locator("#report-list .restriction-row").filter({hasText:name});
  const lift = action => active.locator('[data-lift="'+action+'"]');
  await lift("both").waitFor();
  await fits(admin);
  await audit(admin,"active restrictions");
  await lift("both").click();
  await admin.click('#confirm [value="cancel"]');
  assert.ok(await member.isVisible("#restriction:modal"));
  await lift("suspend").click();
  await admin.click("#confirm-submit");

  // The member can play again without reloading, but the mute still applies.
  await member.waitForSelector("#private:enabled");
  await member.waitForSelector("#restriction-banner");
  await notice(text,reason);
  const remaining = await member.innerText("#restriction");
  assert.ok(!remaining.includes(second) && !remaining.includes(permanentReason));
  await member.click("#restriction-close");
  await member.click("#private");
  await member.click("#create");
  await member.click("#start");
  await member.waitForSelector("#ready");
  assert.ok(await member.isDisabled("#chat-input"));
  await lift("suspend").waitFor({state:"hidden"});
  await lift("mute").waitFor();
  assert.ok(await lift("both").isHidden());
  await lift("mute").click();
  await admin.click("#confirm-submit");
  await active.waitFor({state:"hidden"});
  await member.waitForSelector("#chat-input:enabled");
  assert.equal(await member.textContent("#restriction-details"),"");
  await say(member,"back in chat");
  await member.waitForSelector('#chat-log .own:has-text("back in chat")');
  await member.click("#leave");
  await member.waitForSelector("#lobby");
  assert.ok(await member.isHidden("#restriction-banner"));

  await admin.click("#reports-reviewed");
  await reports.click();
  await admin.waitForSelector("#review-outcome");
  assert.ok(await admin.isHidden("#review-active"));
  assert.equal(await admin.locator("#review-chat > li").count(),0);
  assert.ok(!(await admin.innerText("#review-outcome")).includes(permanentReason));
  console.log("PASS chat filters, target-only reports, suspended lobby, permanent lock and live independent lifts");
}

async function googleButtonRetry(browser,base) {
  const p = await open(browser,base,true,"en-US");
  await p.clock.install();
  await p.route("https://accounts.google.com/gsi/client**", route => route.fulfill({
    contentType:"text/javascript",
    body:"window.google={accounts:{id:{initialize(){},renderButton(el){el.dataset.empty='yes'}}}}"
  }),{times:1});
  await p.click("#account");
  await p.frameLocator("#google iframe").locator('#button[data-empty="yes"]').waitFor({state:"attached"});
  assert.ok(await p.isVisible("#google [role=status]"));
  assert.ok(await p.isHidden("#google iframe"));
  await p.clock.fastForward(16000);
  await p.waitForSelector("#google [role=alert]");
  assert.ok(await p.isVisible("#password"));
  assert.ok(await p.isHidden("#google iframe"));
  await p.click("#google button");
  await p.frameLocator("#google iframe").locator("#fixture-google").waitFor();
  assert.ok(await p.isHidden("#google [role=status]"));
  assert.equal(await p.locator("#google iframe").count(),1);
  console.log("PASS empty Google button remains hidden, times out and retries");
  await p.context().close();
}

async function signupPolicies(browser) {
  const base = await startServer(undefined,true,"","policy","invite");
  const p = await open(browser,base,true,"en-US");
  await p.setViewportSize({width:320,height:650});
  await p.click("#account");
  await authView(p,false);
  await p.tap("#switch-auth");
  await authView(p,true);
  await p.tap("#switch-auth");
  await authView(p,false);
  await p.tap("#switch-auth");
  await verify(p,"invited");
  await p.waitForSelector("#invite-input");
  assert.ok(await p.isHidden("#name") && await p.isHidden("#password"));
  assert.equal((await p.request.get(base+"/api/profile")).status(),401);
  await audit(p,"Google signup with invite");
  await p.fill("#invite-input","MMS12345");
  await p.click("#auth-submit");
  await p.waitForSelector("#auth",{state:"hidden"});
  const {accountId} = await (await p.request.get(base+"/api/profile")).json();
  assert.ok(accountId);
  await p.context().close();

  // Closing signups must still let the invited Google-only member sign in.
  const child = servers.get(base), exited = once(child,"exit");
  child.kill("SIGTERM");
  await exited;
  await startServer(base,true,"","policy","closed");
  const closed = await open(browser,base,true,"en-US");
  await closed.click("#account");
  await closed.waitForSelector("#password");
  assert.ok(await closed.isHidden("#switch-auth"));
  const signup = await closed.request.post(base+"/api/auth/google-nonce",{headers:{Origin:base},data:{intent:"signup"}});
  assert.equal(signup.status(),403);
  assert.equal((await signup.json()).code,"closed");
  const [denied] = await Promise.all([closed.waitForResponse("**/api/auth/google-verify"),verify(closed,"newcomer")]);
  assert.equal(denied.status(),409);
  assert.equal((await denied.json()).code,"google_unknown");
  await closed.waitForSelector("#google [role=alert]");
  assert.equal((await closed.request.get(base+"/api/profile")).status(),401);
  await closed.click("#google button");
  await verify(closed,"invited");
  await closed.waitForSelector("#auth",{state:"hidden"});
  assert.equal((await (await closed.request.get(base+"/api/profile")).json()).accountId,accountId);
  await closed.context().close();
  console.log("PASS invite-only Google signup and returning member login after signups close");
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
    await a.waitForSelector("#online");
    assert.equal(await a.textContent("#online-count"),"약 1명 접속 중");
    const dupe = await a.context().newPage();
    await dupe.goto(secondBase);
    await dupe.waitForSelector("#online");
    assert.equal(await dupe.textContent("#online-count"),"약 1명 접속 중");
    await dupe.close();
    const b = await open(browser,secondBase,true);
    await b.waitForSelector("#online");
    assert.equal(await b.textContent("#online-count"),"약 2명 접속 중");
    console.log("PASS online visitors include guests, count a shared browser once");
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
      await lobbyFits(a);
    }
    await preferences(browser,base,a,b);
    await login(a,true,"mms-temp-password");
    for (const width of [320,360,390,530,531,540,700,736,930,1001,1366]) {
      await a.setViewportSize({width,height:768});
      await lobbyFits(a);
    }
    await lobbyLabels(a);
    await a.click("#record");
    await a.waitForSelector("#empty-history");
    await audit(a,"empty match history");
    assert.ok(await a.isHidden("#history"));
    await a.keyboard.press("Escape");
    await play(a,b,secondBase);
    await practice(b);
    await boardBaseline(browser,base);
    await resultBoard(browser,base,secondBase);
    await hiddenPractice(browser,base,secondBase);
    await idlePractice(browser,base,secondBase);
    await hiddenResults(browser,base);
    await idleResults(browser,base);
    await idleRoomRenewal(browser,base);
    await swipeControls(browser,base);
    await accounts(a,browser,secondBase);
    await interruptedSearch(browser,base);
    await chatExpiry(browser,base,secondBase);
    await pendingReady(browser,base);
    await pendingDeparture(browser,base);
    await multi(browser,a,b,base,secondBase);
    await a.click("#quick");
    await audit(a,"public match choices");
    await a.click("#find");
    await audit(a,"public game settings");
    await a.check('#party [value="2"]');
    await a.click("#start");
    await a.waitForSelector("#ready");
    await b.click("#quick");
    await b.click("#find");
    await b.check('#party [value="2"]');
    await b.click("#start");
    await a.waitForSelector(".rival.p2:not(.absent)");
    await b.waitForSelector(".rival.p1:not(.absent)");
    assert.ok(await a.isHidden("#start-ai"));
    await a.click("#leave");
    await b.click("#leave");
    await Promise.all([a.waitForSelector("#lobby"),b.waitForSelector("#lobby")]);
    await aiMatches(a,b);
    await legacyLinks(browser,base,secondBase);
    await quickReward(browser,base,secondBase);
    await adminGifts(browser);
    await googleButtonRetry(browser,base);
    await signupPolicies(browser);
    await withoutGoogle(browser);
    await restrictionExpiry(browser,base);
    await notificationSchedule(browser,base);
    await notificationPresence(browser,base);
    await idlePresence(browser,base);
    await slowGuestLogin(browser,base);
    await audioSettings(browser,base);
    assert.deepEqual(errors,[]);
    console.log("PASS quick matchmaking, lobby widths, no page errors");
    if (accessibility) console.log("PASS accessibility on",audited.size,"views");
  } finally {
    if(browser) await browser.close();
    for (const child of servers.values()){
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

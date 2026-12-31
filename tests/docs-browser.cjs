// Exercise the two documentation tools without starting a game or opening a database.
const assert = require("node:assert/strict");
const {spawn} = require("node:child_process");
const {once} = require("node:events");
const {readFileSync} = require("node:fs");
const {createInterface} = require("node:readline");
const {pathToFileURL} = require("node:url");
const {chromium} = require("playwright");
const audit = process.env.MMS_A11Y === "1";

async function layout(page, lang) {
  assert.equal(await page.getAttribute("html","lang"),lang);
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    "Horizontal overflow on "+page.url()+" at "+page.viewportSize().width);
  if (audit) {
    const violations = await page.evaluate(async () => (await axe.run()).violations.map(
      issue => [issue.id, issue.nodes.map(n=>n.target)]));
    assert.deepEqual(violations,[],page.url()+" "+JSON.stringify(violations));
  }
}

async function calculator(page, lang) {
  // Local files must remain usable without a running preview server.
  await page.goto(pathToFileURL("docs/tools/score.html").href+"?lang="+lang);
  assert.equal(await page.textContent("#gain"),"+15.0");
  await page.click("#instant");
  assert.equal(await page.textContent("#gain"),"+16.0");
  await page.click("#spread");
  assert.equal(await page.textContent("#gain"),"+19.3");
  await layout(page,lang);
  await page.check("#hardcore");
  assert.equal(await page.textContent("#gain"),"+36.0");
  await page.click("#language");
  await layout(page,lang==="en" ? "ko" : "en");
  await page.press("#time","End");
  assert.equal(await page.inputValue("#time"),"79");
  await page.press("#combo","Home");
  await page.press("#cells","End");
  assert.equal(await page.textContent("#gain"),"+119.0");
  assert.equal(await page.textContent("#estimate"),"+119.0");
  await page.click("#reset");
  assert.equal(await page.textContent("#gain"),"+15.0");
}

function referenceCounts(lang) {
  const file = "docs/architecture/avatars"+(lang==="ko" ? ".kr" : "")+".md";
  // Rows with an integer in the second column belong to the comparison exercise.
  const rows = readFileSync(file,"utf8").matchAll(/^\| [^|]+ \| (\d+) \| /gm);
  return Array.from(rows, match=>Number(match[1]));
}

async function layers(page, origin, lang) {
  await page.goto(pathToFileURL("docs/tools/layers.html").href);
  await page.waitForSelector("#fallback");
  assert.ok(await page.isHidden("#lab"));
  await page.goto(origin+"/layers.html?lang="+lang);
  await page.waitForSelector("#lab");
  const counts = await page.evaluate(() => {
    const example = document.getElementById("example"), seat = document.getElementById("seat");
    const rows = [];
    for (const option of example.options) {
      example.selectedIndex = option.index;
      for (const place of seat.options) {
        seat.selectedIndex = place.index;
        seat.dispatchEvent(new Event("change"));
        const values = Array.from(document.querySelectorAll("#legend strong"), el=>Number(el.textContent));
        if (values.length!==5 || values.reduce((a,b)=>a+b,0)!==40*36) throw Error("Incomplete pixel map");
        if (document.documentElement.scrollWidth>innerWidth) throw Error("Overflow for "+option.text);
        if (place.value==="p1") rows.push(values[4]);
      }
    }
    return rows;
  });
  assert.ok(counts.length>0);
  assert.deepEqual(counts,referenceCounts(lang),"Compare frame zero with the "+lang+" exercise");
  await page.selectOption("#seat","p1");
  await page.selectOption("#example","3");
  assert.equal(await page.inputValue("#x"),"13");
  assert.equal(await page.inputValue("#y"),"24");
  assert.deepEqual(await page.locator("#values code").allTextContents(),
    ["#cac9e3ff","#cac9e3ff","#7db9ffff","#ff9ac7ff"]);
  await layout(page,lang);
  await page.locator("#both").click({position:{x:1,y:1}});
  assert.equal(await page.inputValue("#x"),"0");
  assert.equal(await page.inputValue("#y"),"0");
  await page.fill("#x","38");
  await page.press("#x","ArrowUp");
  await page.press("#x","Tab");
  const other = lang==="en" ? "ko" : "en";
  await page.click("#"+other);
  assert.equal(await page.inputValue("#x"),"39");
  assert.equal(await page.inputValue("#example"),"3");
  await layout(page,other);
}

async function check(origin) {
  assert.match(origin,/^http:\/\/127\.0\.0\.1:\d+$/);
  for (const path of ["/score.html","/layers.html","/web/avatar.js","/web/cat-catalog.js"]) {
    const response = await fetch(origin+path);
    assert.equal(response.status,200,path);
    assert.equal(response.headers.get("cache-control"),"no-store");
    await response.arrayBuffer();
  }
  for (const path of ["/","/web/app.js","/README.md"]) {
    const response = await fetch(origin+path);
    assert.equal(response.status,404,path);
    await response.arrayBuffer();
  }
  const browser = await chromium.launch();
  try {
    for (const [width,lang] of [[320,"en"],[390,"ko"],[680,"ko"],[1260,"en"]]) {
      const errors = [];
      const page = await browser.newPage({locale:lang,viewport:{width,height:840}});
      page.setDefaultTimeout(8000);
      page.on("pageerror",error=>errors.push(error.message));
      page.on("console",msg=>{ if (msg.type()==="error") errors.push(msg.text()); });
      await page.route("**/*",route=>{
        const url = new URL(route.request().url());
        if (url.protocol==="file:" || url.origin===origin) return route.continue();
        errors.push("Unexpected request "+url);
        return route.abort();
      });
      if (audit) await page.addInitScript({path:require.resolve("axe-core/axe.min.js")});
      await calculator(page,lang);
      await layers(page,origin,lang);
      assert.deepEqual(errors,[]);
      await page.close();
      console.log("PASS documentation tools",width,lang,audit ? "with axe-core" : "");
    }
  } finally {
    await browser.close();
  }
}

async function main() {
  const server = spawn("python3",["docs/tools/preview.py"],{stdio:["ignore","pipe","pipe"]});
  let log = "";
  server.stderr.setEncoding("utf8").on("data",chunk=>{ log += chunk; });
  const lines = createInterface({input:server.stdout});
  const ready = new Promise((resolve,reject)=>{
    server.once("error",reject);
    server.once("exit",()=>reject(Error("Preview exited during startup")));
    lines.once("line",resolve);
  });
  const timer = setTimeout(()=>server.kill(),10000);
  try {
    const url = new URL(await ready);
    clearTimeout(timer);
    await check(url.origin);
  } catch (error) {
    if (log) console.error(log.trim());
    throw error;
  } finally {
    clearTimeout(timer);
    lines.close();
    if (server.pid && server.exitCode===null && server.signalCode===null) {
      const exited = once(server,"exit");
      server.kill("SIGINT");
      await exited;
    }
  }
}

main().catch(err=>{ console.error(err); process.exitCode = 1; });

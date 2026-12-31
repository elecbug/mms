// Build a fresh portable copy and follow its local links without a web server.
const assert = require("node:assert/strict");
const {execFileSync} = require("node:child_process");
const {existsSync, mkdtempSync, rmSync} = require("node:fs");
const {tmpdir} = require("node:os");
const {join, sep} = require("node:path");
const {fileURLToPath, pathToFileURL} = require("node:url");
const {chromium} = require("playwright");
const diagrams = process.env.MMS_DIAGRAMS === "1";
const audit = process.env.MMS_A11Y === "1";

async function accessibility(page) {
  if (!audit) return;
  // Preloading stylesheets uses fetch(), which is disabled in the portable copy.
  const issues = await page.evaluate(async () => (await axe.run({preload:false})).violations.map(
    issue => [issue.id, issue.nodes.map(node => node.target)]));
  assert.deepEqual(issues, [], page.url()+" "+JSON.stringify(issues));
}

async function walk(page, root) {
  const urls = new Set([root+"index.html", root+"index.kr.html"]);
  const ids = new Map();
  const links = [];
  let figures = 0;
  for (const url of urls) {
    await page.goto(url);
    const data = await page.evaluate(async () => {
      const images = Array.from(document.images);
      for (const image of images) image.loading = "eager";
      await Promise.all(images.map(image => image.decode()));
      const headings = [...document.querySelectorAll("main [data-peer]")];
      const peer = document.getElementById("reader-language").href.split("#")[0];
      return {
        title:document.title, overflow:document.documentElement.scrollWidth > innerWidth,
        ids:Array.from(document.querySelectorAll("[id]"), el => el.id),
        peer:headings.map(h => peer+"#"+h.dataset.peer),
        links:Array.from(document.links, a => a.href),
        sources:document.querySelectorAll(".language-mermaid").length,
        figures:document.querySelectorAll("figure img[src$='.svg']").length,
        menu:document.querySelectorAll(".library a").length
      };
    });
    assert.ok(!data.overflow, "Page overflow in "+url);
    assert.equal(new Set(data.ids).size, data.ids.length, "Duplicate ID in "+url);
    ids.set(url, new Set(data.ids));
    assert.ok(data.peer.length, "Missing translation links in "+url);
    if (diagrams) assert.equal(data.sources, 0, "Unrendered diagram in "+url);
    figures += data.figures;
    for (const href of [...data.links, ...data.peer]) {
      const target = new URL(href);
      if (target.protocol !== "file:") {
        assert.ok(["http:", "https:"].includes(target.protocol), href);
        continue;
      }
      const file = fileURLToPath(target);
      assert.ok(file.startsWith(fileURLToPath(root)) && existsSync(file), url+" → "+href);
      if (!file.endsWith(".html") || file.includes(sep+"tools"+sep)) continue;
      const documentURL = pathToFileURL(file).href;
      urls.add(documentURL);
      if (target.hash) links.push([url, documentURL, decodeURIComponent(target.hash.slice(1))]);
    }
    assert.ok(data.menu > 0, "Missing library on "+url);
  }
  for (const [from, url, id] of links) assert.ok(ids.get(url).has(id), from+" → "+url+"#"+id);
  assert.equal(figures > 0, diagrams);
  console.log(urls.size+" pages, "+links.length+" section links, "+figures+" diagrams");
  return urls.size;
}

async function reader(page, root, count, width, ko) {
  const index = ko ? "index.kr.html" : "index.html";
  const http = root+"docs/api/http"+(ko ? ".kr" : "")+".html";
  const peer = root+"docs/api/http"+(ko ? "" : ".kr")+".html";
  await page.setViewportSize({width, height:800});
  await page.emulateMedia({colorScheme:ko ? "light" : "dark"});
  await page.goto(root+index);
  await accessibility(page);
  assert.equal(await page.locator("#reader-pages").evaluate(el => el.open), width > 880);
  await page.keyboard.press(ko ? "Control+k" : "/");
  assert.equal(await page.locator("#reader-results a").count(), count / 2);
  await page.fill("#reader-query","mms-nonexistent-search-test");
  assert.equal(await page.locator("#reader-results a").count(), 0);
  await page.fill("#reader-query","ACCESS_TOKEN_TYPE_UNSUPPORTED");
  assert.ok(await page.locator('#reader-results a[href*="credentials"]').count());
  await page.keyboard.press("Escape");
  assert.ok(await page.isHidden("dialog"));
  await page.click("#reader-open");
  await page.fill("#reader-query","/api/auth/session");
  await page.keyboard.press("ArrowDown");
  assert.equal(await page.locator("#reader-results a:focus").count(), 1);
  await page.keyboard.press("ArrowUp");
  assert.ok(await page.locator("#reader-query:focus").count());
  await accessibility(page);
  await page.keyboard.press("Enter");
  await page.waitForURL(http+"#get-apiauthsession");
  await page.goto(http+"#"+encodeURIComponent(ko ? "세션-표시값" : "session-markers"));
  const translated = peer+"#"+encodeURIComponent(ko ? "session-markers" : "세션-표시값");
  await page.waitForFunction(href => document.getElementById("reader-language").href === href, translated);
  await page.click("#reader-language");
  await page.waitForURL(translated);
  await accessibility(page);
  if (width < 400) {
    const box = page.locator("pre[data-hint]").first();
    assert.equal(await box.getAttribute("tabindex"), "0");
    await box.focus();
    await page.keyboard.press("ArrowRight");
    await page.waitForFunction(() => document.activeElement.scrollLeft > 0);
  }
  await page.goto(root+"docs/tools/layers.html?lang="+(ko ? "ko" : "en"));
  await page.waitForSelector("#lab");
  assert.equal(await page.locator("#legend strong").count(), 5);
  await page.goto(root+"docs/tools/score.html?lang="+(ko ? "ko" : "en"));
  assert.equal(await page.textContent("#gain"), "+15.0");
}

async function run() {
  const temp = mkdtempSync(join(tmpdir(), "mms-manual-test-"));
  const output = join(temp, "local copy");
  const root = pathToFileURL(output+sep).href;
  let browser;
  try {
    execFileSync("python3", ["-B", "docs/tools/manual.py", "--output", output, ...(diagrams ? ["--diagrams"] : [])]);
    browser = await chromium.launch();
    const page = await browser.newPage({offline:true, viewport:{width:320, height:760}});
    page.setDefaultTimeout(5000);
    const failures = [];
    page.on("request", request => {
      if (/^https?:/.test(request.url())) failures.push(request.url());
    });
    page.on("pageerror", error => failures.push(error.message));
    page.on("console", message => { if (message.type() === "error") failures.push(message.text()); });
    const count = await walk(page, root);
    if (audit) await page.addInitScript({path:require.resolve("axe-core/axe.min.js")});
    await reader(page, root, count, 390, true);
    await reader(page, root, count, 1440, false);
    assert.deepEqual(failures, []);
    console.log("Offline search, translations, keyboard and embedded examples passed"+(audit ? " with axe-core" : ""));
  } finally {
    if (browser) await browser.close();
    rmSync(temp, {recursive:true, force:true});
  }
}

run().catch(err => { console.error(err); process.exitCode = 1; });

// No fetch or persistent storage. Each language has its own local search index.
"use strict";
(() => {
  const $ = id => document.getElementById("reader-"+id);
  const ko = document.documentElement.lang === "ko";
  const headings = [...document.querySelectorAll("main [data-peer]")];
  const outline = new Map([...$("outline").querySelectorAll("a")].map(a => [decodeURIComponent(a.hash.slice(1)), a]));
  const peer = $("language").getAttribute("href");
  const bar = document.querySelector("header");
  const root = document.body.dataset.root;
  const dialog = $("find"), query = $("query"), results = $("results");
  const compact = matchMedia("(max-width: 55rem)");
  const folded = matchMedia("(max-width: 78rem)");
  let active = null, scheduled = false;

  function panels() {
    $("pages").open = !compact.matches;
    $("outline").open = !folded.matches;
  }

  function scrollRegions() {
    const hint = ko ? "↔ 좌우로 밀어서 더 보기" : "↔ Scroll sideways for more";
    for (const box of document.querySelectorAll(".wide,pre")) {
      const horizontal = box.scrollWidth > box.clientWidth + 1;
      if (horizontal) box.dataset.hint = hint;
      else delete box.dataset.hint;
      if (horizontal || box.scrollHeight > box.clientHeight + 1) box.tabIndex = 0;
      else box.removeAttribute("tabindex");
    }
  }

  function currentLink() {
    scheduled = false;
    const edge = bar.getBoundingClientRect().bottom + 40;
    const fragment = decodeHash();
    let section = headings[0], visible = section;
    for (const heading of headings) {
      const top = heading.getBoundingClientRect().top;
      if (top > edge) {
        if (heading.id === fragment && top < innerHeight) section = heading;
        break;
      }
      section = heading;
      if (outline.has(heading.id)) visible = heading;
    }
    // The last headings on a short page can share the same scroll position.
    const target = fragment && document.getElementById(fragment);
    if (target && target.dataset.peer && document.documentElement.scrollHeight - scrollY <= innerHeight + 1 &&
        target.getBoundingClientRect().top >= bar.clientHeight) section = target;
    $("language").href = section === headings[0] ? peer : peer + "#" + section.dataset.peer;
    const link = outline.get(section.id) || outline.get(visible.id);
    if (link === active) return;
    if (active) active.removeAttribute("aria-current");
    active = link;
    if (active) active.setAttribute("aria-current", "location");
  }

  function decodeHash() {
    try { return decodeURIComponent(location.hash.slice(1)); }
    catch { return ""; }
  }

  function schedule() {
    if (scheduled) return;
    scheduled = true;
    requestAnimationFrame(currentLink);
  }

  $("open").hidden = false;
  panels();
  scrollRegions();
  compact.addEventListener("change", panels);
  folded.addEventListener("change", panels);
  document.addEventListener("toggle", () => requestAnimationFrame(scrollRegions), true);
  document.addEventListener("change", scrollRegions);
  addEventListener("load", () => {
    scrollRegions();
    const current = document.querySelector(".library [aria-current]");
    const library = document.querySelector(".library");
    if (!compact.matches && current) library.scrollTop = Math.max(0, current.offsetTop - library.clientHeight / 3);
    schedule();
  });
  addEventListener("resize", () => { scrollRegions(); schedule(); });
  addEventListener("scroll", schedule, {passive: true});
  addEventListener("hashchange", schedule);
  $("outline").addEventListener("click", event => {
    if (folded.matches && event.target.closest("a")) $("outline").open = false;
  });

  function normalize(value) {
    return value.normalize("NFKC").toLowerCase().trim().replace(/\s+/g, " ");
  }

  function highlight(node, text, terms) {
    const source = text.toLowerCase();
    let offset = 0;
    while (offset < text.length) {
      let start = text.length, length = 0;
      for (const term of terms) {
        const index = source.indexOf(term, offset);
        if (index >= 0 && index < start) {
          start = index;
          length = term.length;
        }
      }
      node.append(text.slice(offset, start));
      if (!length) break;
      const mark = document.createElement("mark");
      mark.textContent = text.slice(start, start + length);
      node.append(mark);
      offset = start + length;
    }
  }

  function hit(row, terms) {
    const [path, page, anchor, section, text] = row;
    const a = document.createElement("a");
    const title = document.createElement("strong");
    const label = document.createElement("small");
    a.href = root + "/" + path + "#" + anchor;
    label.textContent = page !== section ? page : path;
    highlight(title, section, terms);
    a.append(label, title);
    if (text && terms.length) {
      const source = text.toLowerCase();
      const matches = terms.map(term => source.indexOf(term)).filter(i => i >= 0);
      const start = matches.length ? Math.max(0, Math.min(...matches) - 38) : 0;
      const end = start + 160;
      highlight(a, (start ? "…" : "") + text.slice(start, end) + (end < text.length ? "…" : ""), terms);
    }
    a.addEventListener("click", () => dialog.close());
    return a;
  }

  const records = manualIndex.map(row => {
    const page = normalize(row[1]), section = normalize(row[3]);
    return {row, page, section, body: normalize(row[4])};
  });

  function search() {
    const phrase = normalize(query.value);
    const terms = [...new Set(phrase.split(" ").filter(Boolean))];
    const found = [];
    for (const {row, page, section, body} of records) {
      if (!phrase) {
        if (row[1] === row[3]) found.push({row, score: row[0].startsWith("index") ? 1 : 0});
        continue;
      }
      let score = section === phrase ? 500 : section.startsWith(phrase) ? 300 :
        section.includes(phrase) ? 200 : body.includes(phrase) ? 20 : 0;
      if (!terms.every(term => {
        if (section.includes(term)) score += 12;
        else if (body.includes(term)) score += 3;
        else if (page.includes(term)) score++;
        else return false;
        return true;
      })) continue;
      // Prefer the operation itself over a tutorial that quotes its identifier.
      if (row[5] && terms.includes(normalize(row[5]))) score += 300;
      found.push({row, score});
    }
    found.sort((a,b) => b.score - a.score);
    results.replaceChildren(...found.map(({row}) => hit(row, terms)));
    results.scrollTop = 0;
    $("status").textContent = !phrase ? (ko ? "전체 문서" : "All pages") :
      found.length ? (ko ? found.length+"개 검색 결과" : found.length+" results") :
      (ko ? "일치하는 내용이 없습니다. 다른 검색어를 입력해 보세요." : "No matches. Try a different term.");
  }

  function show() {
    query.value = "";
    search();
    dialog.showModal();
    query.focus();
  }

  $("open").addEventListener("click", show);
  $("close").addEventListener("click", () => dialog.close());
  query.addEventListener("input", search);
  dialog.addEventListener("keydown", event => {
    if (event.isComposing) return;
    const first = results.firstElementChild;
    if (event.key === "Escape") {
      event.preventDefault();
      dialog.close();
    } else if (event.key === "Enter" && event.target === query && first) {
      event.preventDefault();
      first.click();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      const a = event.target.closest("a");
      event.preventDefault();
      if (event.key === "ArrowDown") (a ? a.nextElementSibling || a : first)?.focus();
      else (a ? a.previousElementSibling || query : results.lastElementChild)?.focus();
    }
  });
  addEventListener("keydown", event => {
    if (dialog.open || event.isComposing || event.altKey) return;
    if (event.key === "/" || ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k")) {
      event.preventDefault();
      show();
    }
  });
})();

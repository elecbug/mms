// Optional build step. Input and output are JSON arrays on standard I/O.
const {readFileSync} = require("node:fs");
const {chromium} = require("playwright");

async function render(diagrams) {
  const browser = await chromium.launch();
  const output = [];
  const requests = [];
  try {
    const page = await browser.newPage({offline:true, viewport:{width:1640, height:1300}});
    await page.route("**/*", route => {
      requests.push(route.request().url());
      return route.abort();
    });
    await page.addScriptTag({path:require.resolve("mermaid/dist/mermaid.min.js")});
    await page.evaluate(() => mermaid.initialize({
      startOnLoad:false, securityLevel:"strict", htmlLabels:false,
      deterministicIds:true, deterministicIDSeed:"mms"
    }));
    for (const source of diagrams) {
      const svg = await page.evaluate(async ([code, number]) => {
        const {svg} = await mermaid.render("diagram"+number, code);
        const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
        const root = doc.documentElement;
        if (root.localName !== "svg" || !root.hasAttribute("viewBox") ||
            doc.querySelector("parsererror, script, foreignObject, image, a")) {
          throw Error("Expected a self-contained SVG diagram "+number);
        }
        return svg;
      }, [source, output.length]);
      output.push(svg);
    }
    if (requests.length) throw Error("Unexpected network request while rendering diagrams");
    return output;
  } finally {
    await browser.close();
  }
}

render(JSON.parse(readFileSync(0, "utf8")))
  .then(svgs => process.stdout.write(JSON.stringify(svgs)))
  .catch(err => { console.error(err); process.exitCode = 1; });

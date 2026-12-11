// Contact sheet of screenshots, 4 per row at 70% with the file names as captions: run.sh sheet out.png a.png b.png …
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
import { resolve } from "node:path";
import { writeFileSync } from "node:fs";
const { chromium } = createRequire(import.meta.url)("playwright");
const [out, ...files] = process.argv.slice(2);
const html = `<body style="margin:0;background:#888;display:grid;grid-template-columns:repeat(4,273px);gap:4px;font:12px sans-serif">` +
  files.map((f) => `<figure style="margin:0"><img src="${pathToFileURL(resolve(f))}" style="width:273px;display:block"><figcaption>${f.replace(/\.png$/, "")}</figcaption></figure>`).join("") + "</body>";
const b = await chromium.launch();
const p = await b.newPage({ viewport: { width: 1104, height: 600 } });
writeFileSync(resolve(out + ".html"), html); // a file page, so it may load file: images
await p.goto(pathToFileURL(resolve(out + ".html")).href);
await p.screenshot({ path: out, fullPage: true });
await b.close();

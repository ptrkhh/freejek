// Renders posts.json to <date>.jpg and prints each post's Facebook time (19:00 WIB, unix seconds).
const { chromium } = require('playwright');
const assert = require('assert');
const posts = require('./posts.json');

const html = ({ small, big, rows = [], foot, blue }) => {
  const [bg, fg, mark] = blue ? ['#2F3BD9', '#ffffff', '#ffffff'] : ['#ffffff', '#16181D', '#2F3BD9'];
  return `<body style="margin:0;width:1080px;height:1350px;box-sizing:border-box;padding:96px;display:flex;flex-direction:column;font-family:'Noto Sans','Inter',sans-serif;background:${bg};color:${fg}">
<div style="font-size:44px;font-weight:600;opacity:.85">${small}</div>
<div style="flex:1;display:flex;flex-direction:column;justify-content:center;gap:56px">
<div style="font-size:${rows.length ? 96 : 112}px;font-weight:800;line-height:1.08;letter-spacing:-.02em">${big}</div>
${rows.length ? `<div>${rows.map(([a, b]) => `<div style="display:flex;justify-content:space-between;gap:32px;padding:20px 0;border-top:3px solid ${fg}33;font-size:44px;white-space:nowrap"><span>${a}</span><b>${b}</b></div>`).join('')}</div>` : ''}
</div>
<div style="display:flex;align-items:center;gap:28px;font-size:40px">
<svg viewBox="0 0 1024 1024" width="96" height="96"><rect width="1024" height="1024" rx="235" fill="${mark}"/><path d="M340 240h380v120H480v110h210v120H480v194H340z" fill="${bg}"/></svg>
<div><b>freejek.org</b><br><span style="opacity:.8;font-size:34px">${foot}</span></div></div></body>`.replace(/Rp (?=\d)/g, 'Rp&nbsp;');
};

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1080, height: 1350 } });
  for (const post of posts) {
    await page.setContent(html(post));
    const right = await page.evaluate(() => Math.max(...[...document.querySelectorAll('body *')].map((e) => e.getBoundingClientRect().right)));
    const height = await page.evaluate(() => document.documentElement.scrollHeight);
    assert(right <= 985 && height <= 1350, `${post.date}: text does not fit`);
    await page.screenshot({ path: `${__dirname}/${post.date}.jpg`, type: 'jpeg', quality: 95 });
    console.log(post.date, Date.parse(`${post.date}T19:00:00+07:00`) / 1000);
  }
  await browser.close();
})();

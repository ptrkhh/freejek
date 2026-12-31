// Renders static/icons/potongan.png, the picture WhatsApp and others show with a link to freejek.org/potongan. No logo
// and no slogan: groups delete adverts. Everything stands in the middle 630 px, in case it is cropped square.
const { chromium } = require('playwright');
const assert = require('assert');
const row = (a, b) => `<div style="display:flex;justify-content:space-between;font-size:40px"><span>${a}</span><b>Rp&nbsp;${b}</b></div>`;
(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 } });
  await page.setContent(`<body style="margin:0;height:630px;display:grid;place-content:center;font-family:'Noto Sans','Inter',sans-serif;background:#2F3BD9;color:#fff">
<main style="width:590px;display:grid;gap:12px">${row('Penumpang bayar', '15.500')}${row('Driver terima', '11.040')}
<div style="margin:28px 0 24px;font-size:80px;font-weight:800;line-height:1.1;letter-spacing:-.02em;color:#FFB52E;white-space:nowrap">Order Anda<br>berapa persen?</div>
<div style="font-size:28px;white-space:nowrap">Contoh dari serikat driver SPAI, Juli 2026</div></main>`);
  const wide = await page.evaluate(() => document.querySelector('main').scrollWidth);
  assert(wide <= 590, `the text is ${wide}px wide`);
  await page.screenshot({ path: `${__dirname}/../../static/icons/potongan.png` });
  await browser.close();
})();

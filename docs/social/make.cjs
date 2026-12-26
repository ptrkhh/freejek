// Renders posts.json to <date>.jpg and prints each post's Facebook time (19:00 WIB, unix seconds).
// With "instagram": renders instagram.json to ig-<n>.jpg (a carousel to ig-<n>-<slide>.jpg), and the profile grid they make to the path given after it.
const { chromium } = require('playwright');
const assert = require('assert');
const fs = require('fs');
const [set, grid] = process.argv.slice(2);
const posts = require(set === 'instagram' ? './instagram.json' : './posts.json');

const footer = (mark, bg, foot) => `<div style="display:flex;align-items:center;gap:28px;font-size:40px">
<svg viewBox="0 0 1024 1024" width="96" height="96"><rect width="1024" height="1024" rx="235" fill="${mark}"/><path d="M340 240h380v120H480v110h210v120H480v194H340z" fill="${bg}"/></svg>
<div><b>freejek.org</b><br><span style="opacity:.8;font-size:34px">${foot}</span></div></div>`;

const html = ({ small, big, rows = [], foot, blue }) => {
  const [bg, fg, mark] = blue ? ['#2F3BD9', '#ffffff', '#ffffff'] : ['#ffffff', '#16181D', '#2F3BD9'];
  return `<body style="margin:0;width:1080px;height:1350px;box-sizing:border-box;padding:96px;display:flex;flex-direction:column;font-family:'Noto Sans','Inter',sans-serif;background:${bg};color:${fg}">
<div style="font-size:44px;font-weight:600;opacity:.85">${small}</div>
<div style="flex:1;display:flex;flex-direction:column;justify-content:center;gap:56px">
<div style="font-size:${rows.length ? 96 : 112}px;font-weight:800;line-height:1.08;letter-spacing:-.02em">${big}</div>
${rows.length ? `<div>${rows.map(([a, b]) => `<div style="display:flex;justify-content:space-between;gap:32px;padding:20px 0;border-top:3px solid ${fg}33;font-size:44px;white-space:nowrap"><span>${a}</span><b>${b}</b></div>`).join('')}</div>` : ''}
</div>
${footer(mark, bg, foot)}</body>`.replace(/Rp (?=\d)/g, 'Rp&nbsp;');
};

const image = (file) => `data:image/${file.endsWith('png') ? 'png' : 'jpeg'};base64,${fs.readFileSync(`${__dirname}/${file}`, 'base64')}`;
// The app's own icons, read from its source.
const icons = fs.readFileSync(`${__dirname}/../../src/lib/Icon.svelte`, 'utf8');
const icon = (name, size, color = '#2F3BD9') => `<svg viewBox="0 0 24 24" width="${size}" height="${size}" style="flex:none" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="${icons.match(new RegExp(`\\b${name}: "([^"]+)"`))[1]}"/></svg>`;
const thousands = (n) => n.toLocaleString('id-ID');
// How much of what the passenger pays reaches the driver; the gap is drawn hollow.
const bar = ([label, paid, kept, note]) => `<div><div style="display:flex;justify-content:space-between;align-items:baseline;font-size:46px;font-weight:600"><span>${label}</span><b style="font-size:76px">Rp ${thousands(kept)}</b></div>
<div style="display:flex;gap:8px;height:92px;margin-top:12px"><div style="flex:${kept};background:#2F3BD9;border-radius:14px"></div>${kept < paid ? `<div style="flex:${paid - kept};box-sizing:border-box;border:5px solid #2F3BD9;border-radius:14px"></div>` : ''}</div>
${note ? `<div style="text-align:right;font-size:38px;margin-top:12px">${note}</div>` : ''}</div>`;

const burst = (x, y, r, n) => Array.from({ length: n }, (_, i) => (i * 2 * Math.PI) / n).map((a) => `M${x + r * 0.42 * Math.cos(a)} ${y + r * 0.42 * Math.sin(a)}L${x + r * Math.cos(a)} ${y + r * Math.sin(a)}`).join('');
// What stands on a carousel's route: the app's own pickup and destination marks, and what is or isn't there yet.
const round = (style, inner) => `<div style="position:absolute;top:920px;width:120px;height:120px;box-sizing:border-box;border-radius:50%;display:grid;place-items:center;${style}">${inner}</div>`;
const marks = {
  start: () => `${round('left:96px;background:#fff;box-shadow:0 6px 28px #10182855', '<div style="width:76px;height:76px;border-radius:50%;background:#2F3BD9"></div>')}
<div style="position:absolute;top:920px;right:96px;height:120px;padding:0 40px 0 52px;border-radius:60px;background:#2F3BD9;color:#fff;display:flex;align-items:center;gap:12px;font-size:54px;font-weight:700">Geser${icon('right', 68, '#fff')}</div>`,
  x: () => round('left:96px;background:#fff;border:12px solid #2F3BD9', icon('x', 72)),
  check: () => round('left:96px;background:#2F3BD9', icon('check', 80, '#fff')),
  end: () => `<div style="position:absolute;top:920px;left:750px;width:120px;height:120px;border-radius:26px;background:#fff;box-shadow:0 6px 28px #10182855;display:grid;place-items:center"><div style="width:72px;height:72px;border-radius:8px;background:#16181D"></div></div>`,
};
// The route itself, as a background so that it can run off the edge into the next slide.
const line = { start: '156px 970px/924px', end: '0 970px/800px' };

const arts = {
  route: ({ mark }) => marks[mark](),
  newyear: () => `<svg viewBox="0 0 888 500" width="888" height="500" fill="none" stroke="#fff" stroke-width="16" stroke-linecap="round" stroke-linejoin="round"><path d="${burst(610, 190, 180, 12)}${burst(250, 130, 115, 10)}M8 484H880"/><g transform="translate(60 258) scale(11)" stroke-width="1.6"><path d="${icons.match(/\bbike: "([^"]+)"/)[1]}"/></g></svg>`,
  bicycle: () => `<svg viewBox="0 0 888 500" width="888" height="500" fill="none" stroke="#2F3BD9" stroke-width="20" stroke-linecap="round" stroke-linejoin="round">
<circle cx="180" cy="330" r="150"/><circle cx="700" cy="330" r="150"/><path d="M180 330 320 130H610L420 330H180M420 330 300 80M700 330 590 60h-90M240 80h120M150 160H30M180 330 150 160h170"/><circle cx="420" cy="330" r="34" fill="#fff"/><path d="M420 330l46 62h-34 68"/></svg>`,
  list: ({ items }) => `<div style="display:grid;gap:24px">${items.map(([i, text]) => `<div style="display:flex;align-items:center;gap:32px;padding:34px 36px;border-radius:32px;background:#fff;font-size:46px;font-weight:600">${icon(i, 64)}${text}</div>`).join('')}</div>`,
  tiles: ({ items }) => `<div style="display:grid;grid-template-columns:1fr 1fr;gap:24px">${items.map(([i, text]) => `<div style="display:flex;align-items:center;gap:28px;padding:44px 36px;border-radius:32px;background:#EEF0FF;font-size:52px;font-weight:700">${icon(i, 88)}${text}</div>`).join('')}</div>`,
  bars: ({ items }) => `<div style="display:grid;gap:44px">${items.map(bar).join('')}</div>`,
  founder: () => `<img src="${image('../../static/patrick.jpg')}" style="width:460px;height:460px;border-radius:50%">`,
  // Down to the fare.
  phone: () => `<div style="position:absolute;left:248px;top:436px;width:584px;height:914px;overflow:hidden;box-sizing:border-box;border:14px solid #16181D;border-bottom:0;border-radius:64px 64px 0 0;background:#fff"><img src="${image('screens/quote.png')}" style="width:100%;height:882px;object-fit:cover;object-position:top;display:block"></div>`,
  steps: ({ items }) => `<div style="display:grid;gap:22px">${items.map(([shot, text], i) => `<div style="display:flex;align-items:center;gap:24px;height:178px;padding:0 28px;border-radius:32px;background:#fff"><b style="font-size:88px;color:#2F3BD9;width:56px">${i + 1}</b><span style="flex:1;font-size:40px;font-weight:700;line-height:1.15">${text}</span><img src="${image(`screens/${shot}.png`)}" style="width:540px;display:block"></div>`).join('')}</div>`,
};

const instagram = (post) => {
  const [bg, fg, mark] = { blue: ['#2F3BD9', '#ffffff', '#ffffff'], tint: ['#EEF0FF', '#16181D', '#2F3BD9'] }[post.bg] ?? ['#ffffff', '#16181D', '#2F3BD9'];
  const title = `<div style="font-size:${post.size ?? 100}px;font-weight:800;line-height:1.08;letter-spacing:-.02em">${post.big}${post.text ? `<div style="font-size:${post.mark ? 54 : 44}px;font-weight:400;line-height:1.35;letter-spacing:0;margin-top:${post.mark ? 32 : 20}px">${post.text}</div>` : ''}</div>`;
  const art = arts[post.art](post);
  return `<body style="margin:0;position:relative;width:1080px;height:1350px;box-sizing:border-box;padding:96px;display:flex;flex-direction:column;font-family:'Noto Sans','Inter',sans-serif;background:${post.mark ? `linear-gradient(#2F3BD9,#2F3BD9) ${line[post.mark] ?? '0 970px/1080px'} 20px no-repeat ` : ''}${bg};color:${fg}">
<div style="font-size:44px;font-weight:600;opacity:.85">${post.small}</div>
<div style="flex:1;display:flex;flex-direction:column;gap:48px;${post.art === 'phone' ? 'padding-top:24px' : 'justify-content:center'}${post.mark ? ';padding-bottom:230px' : ''}">${post.art === 'founder' ? art + title : title + art}</div>
${post.foot ? footer(mark, bg, post.foot) : ''}</body>`.replace(/Rp (?=\d)/g, 'Rp&nbsp;');
};

// The profile as it will look: pinned first, then newest first, three to a row, each cut to 3:4 from the centre.
const profile = () => `<body style="margin:0;display:grid;grid-template-columns:repeat(3,360px);gap:4px;background:#fff">${[...[...posts].reverse().sort((a, b) => !!b.pinned - !!a.pinned).map((p) => (p.slides ? `${p.file}-1` : p.file)), 'post-3', 'post-1'].map((f) => `<img src="${image(`${f}.jpg`)}" style="width:360px;height:480px;object-fit:cover;display:block">`).join('')}</body>`;

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1080, height: 1350 } });
  const pages = posts.flatMap((p) => (p.slides ? p.slides.map((slide, i) => ({ ...p, ...slide, file: `${p.file}-${i + 1}` })) : p));
  for (const post of pages) {
    const name = post.file ?? post.date;
    await page.setContent(post.file ? instagram(post) : html(post));
    const right = await page.evaluate(() => Math.max(...[...document.querySelectorAll('body *')].map((e) => e.getBoundingClientRect().right)));
    const height = await page.evaluate(() => document.documentElement.scrollHeight);
    assert(right <= 985 && height <= 1350, `${name}: text does not fit`);
    await page.screenshot({ path: `${__dirname}/${name}.jpg`, type: 'jpeg', quality: 95 });
    if (post.file) {
      const words = post.caption.split(/\s+/).length;
      assert(words >= 30 && words <= 90, `${name}: ${words} words in the caption`);
      console.log(name, words, 'words');
    } else console.log(post.date, Date.parse(`${post.date}T19:00:00+07:00`) / 1000);
  }
  if (grid) {
    await page.setViewportSize({ width: 1088, height: 1 });
    await page.setContent(profile());
    await page.screenshot({ path: grid, fullPage: true });
  }
  await browser.close();
})();

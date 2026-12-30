// Renders posts.json to <date>.jpg and prints each post's Facebook time (unix seconds), then the pictures that instagram.json
// makes for itself ("make") to ig-<date>.jpg.
// With "instagram": renders its first posts, up to 2026 ("file"), to ig-<n>.jpg (a carousel to ig-<n>-<slide>.jpg), and the
// whole profile grid to the path given after it.
const { chromium } = require('playwright');
const assert = require('assert');
const fs = require('fs');
const [set, grid] = process.argv.slice(2);
const feed = require('./instagram.json');
const posts = set === 'instagram' ? feed.filter((p) => p.file)
  : [...require('./posts.json'), ...feed.filter((p) => p.make).map((p) => ({ date: `ig-${p.when.slice(0, 10)}`, ...p.make }))];

// Per background: the card, its text, the lines and quiet fills of a drawing, and what stands on the ground of a scene.
const themes = {
  white: { bg: '#ffffff', fg: '#16181D', line: '#2F3BD9', soft: '#EEF0FF', mark: '#2F3BD9' },
  tint: { bg: '#EEF0FF', fg: '#16181D', line: '#2F3BD9', soft: '#ffffff', mark: '#2F3BD9' },
  blue: { bg: '#2F3BD9', fg: '#ffffff', line: '#ffffff', soft: '#4F5AE8', mark: '#ffffff' },
};
const theme = ({ bg, blue }) => themes[bg ?? (blue ? 'blue' : 'white')];

const footer = (mark, bg, foot, color = '') => `<div style="position:relative;display:flex;${color && `color:${color};`}align-items:center;gap:28px;font-size:40px">
<svg viewBox="0 0 1024 1024" width="96" height="96"><rect width="1024" height="1024" rx="235" fill="${mark}"/><path d="M340 240h380v120H480v110h210v120H480v194H340z" fill="${bg}"/></svg>
<div><b>freejek.org</b><br><span style="opacity:.8;font-size:34px">${foot}</span></div></div>`;

const table = (rows, fg) => `<div>${rows.map(([a, b]) => `<div style="display:flex;justify-content:space-between;gap:32px;padding:20px 0;border-top:3px solid ${fg}33;font-size:44px;white-space:nowrap"><span>${a}</span><b>${b}</b></div>`).join('')}</div>`;

const html = (post) => {
  const { small, big, rows = [], foot } = post;
  const { bg, fg, mark } = theme(post);
  return `<body style="margin:0;width:1080px;height:1350px;box-sizing:border-box;padding:96px;display:flex;flex-direction:column;font-family:'Noto Sans','Inter',sans-serif;background:${bg};color:${fg}">
<div style="font-size:44px;font-weight:600;opacity:.85">${small}</div>
<div style="flex:1;display:flex;flex-direction:column;justify-content:center;gap:56px">
<div style="font-size:${post.size ?? (rows.length ? 96 : 112)}px;font-weight:800;line-height:1.08;letter-spacing:-.02em">${big}</div>
${rows.length ? table(rows, fg) : ''}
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
  list: ({ items }) => `<div style="display:grid;gap:24px">${items.map(([i, text]) => `<div style="display:flex;align-items:center;gap:32px;padding:34px 36px;border-radius:32px;background:#fff;color:#16181D;font-size:46px;font-weight:600">${icon(i, 64)}${text}</div>`).join('')}</div>`,
  tiles: ({ items }) => `<div style="display:grid;grid-template-columns:1fr 1fr;gap:24px">${items.map(([i, text]) => `<div style="display:flex;align-items:center;gap:28px;padding:44px 36px;border-radius:32px;background:#EEF0FF;font-size:52px;font-weight:700">${icon(i, 88)}${text}</div>`).join('')}</div>`,
  bars: ({ items }) => `<div style="display:grid;gap:44px">${items.map(bar).join('')}</div>`,
  // Down to the fare.
  phone: () => `<div style="position:absolute;left:248px;top:436px;width:584px;height:914px;overflow:hidden;box-sizing:border-box;border:14px solid #16181D;border-bottom:0;border-radius:64px 64px 0 0;background:#fff"><img src="${image('screens/quote.png')}" style="width:100%;height:882px;object-fit:cover;object-position:top;display:block"></div>`,
  steps: ({ items }) => `<div style="display:grid;gap:22px">${items.map(([shot, text], i) => `<div style="display:flex;align-items:center;gap:24px;height:178px;padding:0 28px;border-radius:32px;background:#fff"><b style="font-size:88px;color:#2F3BD9;width:56px">${i + 1}</b><span style="flex:1;font-size:40px;font-weight:700;line-height:1.15">${text}</span><img src="${image(`screens/${shot}.png`)}" style="width:540px;display:block"></div>`).join('')}</div>`,
};

// Parts used in more than one drawing. Colours come from the card (see themes); --hot is the one warm accent, for the one thing to look at.
const path = (name) => icons.match(new RegExp(`\\b${name}: "([^"]+)"`))[1];
const app = (name, x, y, size, w = 2) => `<path transform="translate(${x} ${y}) scale(${size / 24})" stroke-width="${w}" d="${path(name)}"/>`;
const at = (x, y, scale, inner, turn = 0, width = 20) => `<g transform="translate(${x} ${y}) rotate(${turn}) scale(${scale})" stroke-width="${width / scale}">${inner}</g>`;
const dark = 'style="fill:#16181D"';
const pin = (cls = 'h') => `<path class="${cls}" d="M0 0C-95 -115 -130 -170 -130 -235a130 130 0 0 1 260 0C130 -170 95 -115 0 0z"/><circle class="w" cx="0" cy="-235" r="46"/>`;
// A scooter facing right, standing on y = 0, 620 wide.
const scooter = `<path d="M485 -330L520 -85"/><circle class="w" cx="110" cy="-85" r="75"/><circle class="w" cx="520" cy="-85" r="75"/>
<path class="s" d="M30 -205C28 -275 70 -310 130 -310H290C288 -235 300 -165 345 -155H408C432 -205 446 -290 452 -375L506 -385C512 -285 492 -190 462 -100H262C250 -165 200 -200 130 -200C90 -200 60 -190 30 -205z"/>
<path d="M425 -150A100 100 0 0 1 612 -130M478 -385L430 -425H385M455 -405L478 -480"/><ellipse class="s" cx="488" cy="-494" rx="34" ry="21" transform="rotate(-24 488 -494)"/><path stroke-width="46" d="M85 -325H270"/><path stroke-width="16" d="M110 -85h.01M520 -85h.01"/>`;
const drops = (list, len = 70) => list.map(([x, y]) => `M${x} ${y}l${-len * 0.28} ${len}`).join('');

const helmetShell = `<path class="s" d="M-290 40C-310 -200 -160 -330 20 -330C190 -330 290 -230 305 -90L70 -60C50 20 70 110 140 150L110 190C-20 210 -160 200 -250 160C-280 120 -290 80 -290 40z"/><path class="w" d="M70 -60L305 -90C330 -10 320 70 290 130L140 150C70 110 50 20 70 -60z"/><circle class="b" cx="30" cy="-40" r="14"/>`;

const leaf = `<path class="s" d="M0 0C40 -120 180 -200 330 -150C260 -60 130 0 0 0z"/><path stroke-width="12" d="M0 0C90 -70 180 -110 270 -128"/>`;

const house = '<path class="b" d="M-90 0L20 -95L130 0V130H-90z"/><path class="w n" d="M-10 40h60v90h-60z"/>';

const waves = (y) => `M-20 ${y}${'q60 -50 120 0t120 0'.repeat(5)}V1200H-20z`;

const scenes = {
  // The pin stands on the wrong street; the house it should be at is a dotted walk away.
  wrongpin: { bottom: 780, draw: () => `<g class="n"><path class="s" d="M0 0H1080V760H0z"/></g>
<g style="stroke:var(--bg)" stroke-width="76"><path d="M-60 250L1140 90M-60 700L1140 520M250 -60L400 860M800 -60L730 860"/></g>
<g style="stroke:var(--bg)" stroke-width="40"><path d="M300 430L770 370M940 -40L960 560"/></g>
<path stroke-dasharray="1 40" d="M345 640L560 612L575 415L600 395"/>
${at(655, 200, 1, house)}
${at(330, 640, 1.45, pin())}` },
  // One big note, and only empty places where the change should lie.
  note: { top: 560, draw: () => `${at(540, 770, 0.92, `<rect class="s" x="-430" y="-185" width="860" height="370" rx="28"/><rect x="-385" y="-140" width="770" height="280" rx="14" stroke-width="10"/><circle class="w" r="96"/><text class="b n" x="0" y="26" text-anchor="middle" font-size="76" font-weight="800">Rp</text><g class="b n" font-size="62" font-weight="800"><text x="-350" y="-70">100.000</text><text x="350" y="118" text-anchor="end">100.000</text></g>`, -6)}
<g stroke-dasharray="26 34" stroke-width="14"><circle cx="156" cy="1064" r="52"/><circle cx="308" cy="1064" r="52"/><rect x="412" y="1010" width="260" height="108" rx="16"/><rect x="724" y="1010" width="260" height="108" rx="16"/></g>` },
  // The wheel hangs from the upper edge and stands on the road; the triangle is on its shoulder.
  tyre: { bottom: 660, draw: () => `<g transform="translate(0 -62)"><circle class="b" cx="540" cy="60" r="600"/><circle cx="540" cy="60" r="612" stroke-width="44" stroke-dasharray="52 26" stroke-linecap="butt"/><circle class="w" cx="540" cy="60" r="345"/><circle cx="540" cy="60" r="300"/><g stroke-width="46"><path d="M540 60L280 190M540 60L800 190M540 60V350"/></g><circle class="b" cx="540" cy="60" r="70"/>
<path class="h n" d="M540 610L470 490H610z"/><path d="M-20 700H1100"/></g>` },
  // The back of a motorbike with a plate without a number: it matches.
  plate: { top: 645, ground: 1120, draw: () => `<rect class="b" x="455" y="900" width="170" height="260" rx="50"/><path style="stroke:var(--bg)" stroke-width="12" d="M470 1010l30 20M470 1055l30 20M610 1010l-30 20M610 1055l-30 20M540 1000v90"/><path stroke-width="50" d="M430 680H650"/><path class="s" d="M400 705H680L650 810H430z"/><path class="b" d="M480 742H600L590 780H490z"/><path d="M405 750H320M675 750H760"/><circle class="s" cx="294" cy="750" r="28"/><circle class="s" cx="786" cy="750" r="28"/><rect class="w" x="270" y="800" width="540" height="180" rx="26"/><g class="s" stroke-dasharray="22 28" stroke-width="12"><rect x="312" y="838" width="76" height="104" rx="12"/><rect x="420" y="838" width="240" height="104" rx="12"/><rect x="692" y="838" width="76" height="104" rx="12"/></g><circle class="h" cx="838" cy="960" r="88"/><path style="stroke:#16181D" stroke-width="28" d="M798 962l28 28 52 -58"/>` },
  // A gate across the alley.
  gate: { top: 420, ground: 1110, draw: () => `<path class="s" d="M-20 560H180V1110H-20zM900 560H1100V1110H900z"/><path d="M-20 700H180M-20 840H180M-20 980H180M80 560V700M80 840V980M900 700H1100M900 840H1100M900 980H1100M1000 560V700M1000 840V980" stroke-width="12"/><path d="M200 660H880M200 1040H880M200 620V1100M880 620V1100M313 660V1040M426 660V1040M540 660V1040M654 660V1040M767 660V1040"/><path d="M480 830V770a60 60 0 0 1 120 0V830"/><rect class="h" x="440" y="830" width="200" height="160" rx="24"/><path d="M540 895v30"/>` },
  // A letter as bait: the hook goes through its corner.
  bait: { bottom: 550, draw: () => `<g transform="translate(440 215) rotate(-7)"><path class="s" d="M0 0H190L270 80V320H0z"/><path d="M190 0V80H270M60 90h70M60 150h150"/><rect class="h" x="-46" y="195" width="290" height="116" rx="22"/><text class="n" x="99" y="273" text-anchor="middle" font-size="68" font-weight="800" ${dark}>.apk</text></g>
<g style="stroke:var(--fg)" stroke-width="22"><path d="M560 -20V70M560 118V255a58 58 0 0 1 -116 0V215l-34 44"/><circle cx="560" cy="94" r="24"/></g>` },
  // A helmet of 1971, still shaped like a builder's.
  helmet71: { top: 540, draw: () => `${at(540, 850, 0.9, `<path d="M-250 110C-190 330 190 330 250 110" stroke-width="16"/><rect class="b" x="-50" y="248" width="100" height="44" rx="14"/><path class="s" d="M-330 60C-330 -160 -190 -290 0 -290C190 -290 330 -160 330 60z"/><path d="M-190 40C-190 -90 -160 -180 -120 -240M190 40C190 -90 160 -180 120 -240"/><path class="h" d="M-62 50V-250C-62 -330 62 -330 62 -250V50z"/><path class="b" d="M-400 60H400C440 60 440 110 400 110H-400C-440 110 -440 60 -400 60z"/>`)}` },
  // A banana tree in the pothole: every village's own road sign.
  pothole: { top: 430, footOnLine: true, draw: () => `<path class="b n" d="M0 960H1080V1350H0z"/><path style="stroke:var(--bg)" stroke-width="22" d="M-20 1050H130M960 1050H1100"/><path class="n" ${dark} d="M250 1050C270 990 380 1010 440 985C560 960 640 1000 720 990C800 985 860 1020 830 1060C820 1110 700 1090 640 1115C540 1135 460 1100 380 1110C300 1115 240 1090 250 1050z"/><path style="stroke:#16181D" stroke-width="10" d="M250 1050L190 1020M835 1060L900 1100M700 1095L730 1130"/><path class="s" d="M490 1050L512 740H568L590 1050C560 1066 520 1066 490 1050z"/>${[[2, 0.95], [-58, 0.95], [-122, 0.95], [-182, 0.95], [40, 0.95]].map(([turn, k]) => at(540, 750, k, leaf, turn)).join('')}<path class="h" d="M590 800C600 860 640 880 690 870C680 900 640 915 600 900C620 930 650 935 670 930C640 970 580 950 566 900V800z" stroke-width="14"/>` },
  // The proof of payment is a picture: so it hangs in a frame.
  frame: { top: 560, draw: () => `<path d="M300 760L540 610L780 760" stroke-width="12"/><circle class="b" cx="540" cy="605" r="14"/><rect class="h" x="230" y="750" width="620" height="360" rx="20"/><rect class="w" x="290" y="810" width="500" height="240" rx="8"/><circle class="b" cx="410" cy="930" r="62"/><path style="stroke:var(--bg)" d="M382 932l20 20 38 -42"/><path d="M530 890H730M530 965H660"/>` },
  // Locked out, and nobody says why.
  lockq: { top: 795, draw: () => `<g transform="translate(173 356) scale(.68)" stroke-width="28"><path d="M430 850V790a110 110 0 0 1 220 0V850" stroke-width="40"/><rect class="h" x="350" y="850" width="380" height="270" rx="40"/><text class="n" x="540" y="1060" text-anchor="middle" font-size="210" font-weight="800" ${dark}>?</text></g>` },
  // The water stands above the wheels.
  flood: { top: 830, ground: 1130, draw: () => `${at(300, 1190, 0.72, scooter)}<path class="b" d="${waves(1060)}"/>` },
  // A misted windscreen, half of it wiped, and the question drawn on the other half with a finger.
  windshield: { top: 712, ground: 1120, draw: () => `<path class="s" d="M200 740H880C930 740 950 770 970 810L1070 1130H10L110 810C130 770 150 740 200 740z"/><path class="w n" d="M560 1120A330 330 0 0 1 985 890L1055 1120z"/><path d="M560 1110A330 330 0 0 1 980 880" stroke-width="10" stroke-dasharray="1 26"/><path stroke-width="26" d="M880 1115L700 850"/><path stroke-width="26" d="M480 1115L180 1060"/><text class="h" x="340" y="1010" text-anchor="middle" font-size="260" font-weight="800" stroke-width="10">?</text>` },
  // Two hangers in the rain: the cape, and the jacket with trousers.
  raincoats: { top: 450, draw: () => `<path d="M60 500H1020"/><path stroke-width="16" d="${drops([[36, 560], [120, 540], [44, 740], [560, 560], [585, 730], [540, 880], [600, 1000], [1010, 570], [1040, 760], [1000, 930], [420, 545], [680, 535]], 60)}"/><path d="M290 500V540M800 500V540" stroke-width="14"/>
<path class="s" d="M235 655C165 690 120 750 104 810L76 1020C140 1056 210 1016 290 1046C370 1016 440 1056 504 1020L476 810C460 750 415 690 345 655z"/><path class="s" d="M235 665C215 580 245 540 290 540C335 540 365 580 345 665C310 690 270 690 235 665z"/><path class="w" stroke-width="14" d="M258 650C250 600 268 578 290 578C312 578 330 600 322 650C302 664 278 664 258 650z"/><path d="M290 740V960M180 830L160 1000M400 830L420 1000" stroke-width="14"/>
<path class="s" d="M745 655H855L915 690L978 878L918 900L880 790V850H720V790L682 900L622 878L685 690z"/><path class="s" d="M748 665C730 580 758 540 800 540C842 540 870 580 852 665C822 685 778 685 748 665z"/><path class="w" stroke-width="14" d="M770 650C764 600 780 578 800 578C820 578 836 600 830 650C812 662 788 662 770 650z"/><path d="M800 690V840" stroke-width="14"/><path class="s" d="M724 872H876L896 1116H822L800 950L778 1116H704z"/>` },
  // The big one and the small one.
  helmets: { top: 690, ground: 1120, draw: () => `${at(350, 962, 0.74, helmetShell)}${at(770, 1026, 0.42, helmetShell.replace('class="s"', 'class="h"'), 0, 18)}` },
  // A skirt as it lies on somebody who sits: brought forward, and ending on the seat, not at the wheel.
  skirt: { top: 440, ground: 1110, draw: () => `${at(180, 1100, 1.12, scooter)}<path class="h" d="M352 520H458C462 590 482 622 522 636C566 650 594 664 600 696C604 722 598 746 604 768C572 786 540 760 500 774C462 786 424 762 390 772C366 778 344 768 322 768C316 680 350 610 352 520z"/><path d="M350 560H462"/><path stroke-width="12" d="M400 610C384 660 392 716 384 752M470 650C462 690 474 720 466 756M544 668C552 700 546 726 552 752"/><path stroke-width="16" d="M112 930C80 800 130 690 262 672M206 622L264 672L214 730"/>` },
  // Rain, a stall's awning, and a scooter that has stopped under it.
  warung: { top: 450, ground: 1110, draw: () => `<path d="${drops([[80, 520], [230, 470], [390, 510], [130, 690], [290, 640], [60, 860], [215, 820], [330, 930], [120, 1000], [560, 480], [720, 500], [880, 470], [1030, 510]])}"/>
<path class="s" d="M620 800H1100V1110H620z"/><path d="M620 930H1100M700 930V880M790 930V850M880 930V880" stroke-width="16"/><path d="M430 760V1110"/>
${[0, 1, 2, 3, 4, 5].map((i) => `<path class="${i % 2 ? 'w' : 'b'}" d="M${440 + i * 118} 600H${558 + i * 118}L${520 + i * 125} 720a62 62 0 0 1 -125 0z"/>`).join('')}${at(480, 1100, 0.66, scooter)}` },
  // Three scooters in line; the first one is somebody's own driver.
  first: { top: 540, ground: 1110, draw: () => `<g opacity=".3">${at(-180, 1100, 0.6, scooter)}${at(120, 1100, 0.6, scooter)}</g>${at(480, 1100, 0.9, scooter)}<path class="h" transform="translate(500 545) scale(9)" stroke-width="2.2" d="${path('heart')}"/>` },
  // The road home, and the lamp that is still on.
  homeward: { top: 540, draw: () => `<path class="s n" d="M0 860C300 800 700 800 1080 860V1350H0z"/><path class="b n" d="M640 1350C760 1150 420 1080 560 980C650 920 760 900 770 840L800 840C810 920 760 960 720 1000C660 1080 1000 1130 1080 1350z"/><path style="stroke:var(--bg)" stroke-width="12" stroke-dasharray="34 40" d="M850 1330C830 1160 540 1120 640 1000C700 950 770 920 785 860"/>
${at(770, 700, 1.05, '<path class="b" d="M-110 0L0 -100L110 0V140H-110z"/><rect class="h n" x="-45" y="10" width="90" height="80" rx="8"/>')}<path class="b n" d="M250 610a80 80 0 1 0 90 110a66 66 0 0 1 -90 -110z"/><path stroke-width="16" d="M130 780h.01M470 640h.01M560 740h.01M960 590h.01"/>` },
  // The name in the chat, and the sandals that came out.
  sandals: { top: 580, draw: () => `<path class="s" d="M96 640a40 40 0 0 1 40 -40H436a40 40 0 0 1 40 40V780a40 40 0 0 1 -40 40H240L160 900V820H136a40 40 0 0 1 -40 -40z"/><text class="b n" x="286" y="746" text-anchor="middle" font-size="96" font-weight="800">Dewi</text>
${[[660, -7], [880, 7]].map(([x, turn]) => at(x, 850, 1, '<path class="s" d="M-10 -255C80 -255 100 -160 85 -60C75 10 80 60 80 130C80 220 50 255 0 255C-50 255 -80 220 -80 130C-80 60 -75 10 -85 -60C-100 -160 -80 -255 -10 -255z"/><path style="stroke:var(--hot)" stroke-width="46" d="M-62 40C-60 -60 -30 -110 0 -140C30 -110 60 -60 62 40"/><path class="b" stroke-width="30" d="M0 -146h.01"/>', turn)).join('')}` },
  // The map says straight on, the passenger says left.
  crossroads: { top: 540, draw: () => `<path class="b n" d="M690 540H910V1350H690zM0 720H1080V940H0z"/><path style="stroke:var(--bg)" stroke-width="12" stroke-dasharray="34 34" d="M960 830H1080M800 1180V1350"/><path style="stroke:var(--bg)" stroke-width="40" d="M800 1120V600M730 670L800 600L870 670"/><path style="stroke:var(--hot)" stroke-width="48" d="M800 1120V880Q800 830 750 830H170M260 740L170 830L260 920"/>` },
  // A motorbike with an airliner's wings, over the traffic.
  okada: { top: 480, ground: 1120, draw: () => `${[-60, 230, 520, 810].map((x) => app('car', x, 895, 280, 1.7)).join('')}${at(330, 880, 0.62, `<path class="h" d="M20 -250L-150 -390H-60L120 -270z"/>${scooter}<path class="h" d="M340 -190L60 70H190L470 -150z"/>`, -14, 18)}<path stroke-width="14" stroke-dasharray="60 40" d="M30 850C110 850 190 835 260 810"/>` },
  // A slice comes off every note: a fifth of its height at most, as the first row says.
  scissors: { top: 750, draw: () => `<path class="s" d="M96 768H740V1018H96z"/><circle class="w" cx="400" cy="893" r="66"/><text class="b n" x="400" y="915" text-anchor="middle" font-size="62" font-weight="800">Rp</text><path class="h" stroke-width="14" d="M96 1050H560L740 1078V1126L560 1098H96z"/><g style="stroke:var(--fg)" stroke-width="28"><path d="M540 1074L890 980M540 996L890 1088"/><circle class="w" cx="928" cy="962" r="50"/><circle class="w" cx="928" cy="1104" r="50"/></g>` },
  // Where to, the route, and a price before anything else is asked.
  farephone: { top: 540, ground: 1120, draw: () => `<rect class="w" x="230" y="560" width="620" height="800" rx="80"/><path stroke-width="16" d="M480 604h120"/><rect class="s" x="280" y="650" width="520" height="104" rx="30" stroke-width="12"/>${app('search', 304, 672, 60, 5)}<path stroke-width="16" d="M390 702H640"/><path stroke-width="26" d="M340 1050V880H560V960H720V850"/><circle class="b" cx="340" cy="1050" r="34" style="stroke:var(--bg)"/><rect class="b" x="686" y="800" width="68" height="68" rx="10" style="stroke:var(--bg)"/><rect class="h" x="560" y="985" width="400" height="150" rx="75"/><text class="n" ${dark} x="760" y="1088" text-anchor="middle" font-size="84" font-weight="800">Rp</text>` },
  // The helmet stays on the seat.
  refused: { top: 570, ground: 1110, draw: () => `${at(220, 1100, 0.98, scooter)}${at(395, 690, 0.42, helmetShell.replace('class="s"', 'class="h"'), 0, 18)}` },
  // He is at the gate already.
  waiting: { top: 540, ground: 1110, draw: () => `<path d="M610 780H1100M610 1000H1100"/>${[660, 770, 880, 990].map((x) => `<path class="s" d="M${x - 36} 1100V730L${x} 680L${x + 36} 730V1100z"/>`).join('')}${at(70, 1100, 0.78, scooter)}<circle class="h" cx="210" cy="660" r="100"/><path style="stroke:#16181D" d="M210 600V660L250 690"/>` },
  // Seven of ten.
  seven: { top: 645, draw: () => `${Array.from({ length: 10 }, (_, i) => at(170 + (i % 5) * 185, 775 + Math.floor(i / 5) * 225, 0.27, helmetShell.replace('class="s"', `class="${i < 7 ? 'h' : 'w'}"`), 0, 13)).join('')}` },
  // A wide road, a barrier, and your driver on the other side.
  median: { top: 1350, draw: () => `<path class="s n" d="M0 700H1080V1120H0z"/><path d="M0 700H1080M0 1120H1080"/>${at(690, 810, 0.52, scooter, 0, 16)}<g class="w">${[0, 1, 2, 3, 4, 5].map((i) => `<path d="M${-20 + i * 190} 940L${10 + i * 190} 870H${140 + i * 190}L${170 + i * 190} 940z"/>`).join('')}</g><path stroke-dasharray="50 40" stroke-width="12" d="M0 1030H1080"/>${at(180, 1110, 0.72, pin(), 0, 20)}` },
  // A map with one alley that only the people who live there know.
  dashmap: { bottom: 760, draw: () => `<g class="s">${[[-40, -40, 330, 260], [360, -40, 360, 260], [790, -40, 330, 260], [-40, 290, 330, 420], [790, 290, 330, 180], [790, 540, 330, 170]].map(([x, y, w, h]) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="26"/>`).join('')}<rect x="360" y="290" width="150" height="420" rx="26"/><rect x="620" y="290" width="100" height="420" rx="26"/></g><path style="stroke:var(--hot)" stroke-width="46" stroke-dasharray="44 74" d="M565 320V700"/>${at(120, 470, 0.7, house)}${at(900, 100, 0.7, house)}` },
  // It comes with a plug instead of a sound.
  quiet: { top: 430, ground: 1110, draw: () => `${at(360, 1100, 1.05, scooter)}<path d="M390 850C260 850 330 640 200 640C110 640 90 720 110 790"/><path class="h" d="M50 800H190V880a70 70 0 0 1 -140 0z"/><path d="M85 960V1010M155 960V1010" /><path class="h" d="M600 810L520 930H590L560 1030L660 900H590z" stroke-width="14"/>` },
  // Asleep, until the speed bump.
  bump: { top: 540, ground: 1110, draw: () => `<path class="h n" d="M900 560a110 110 0 1 0 110 150a90 90 0 0 1 -110 -150z"/><path class="b" d="M430 1115C480 1010 780 1010 830 1115z"/><g style="stroke:var(--bg)" stroke-width="22"><path d="M560 1050L530 1110M640 1045V1110M720 1050L745 1110"/></g>${at(250, 1080, 0.72, scooter, -16)}<g class="b n" font-weight="800"><text x="120" y="850" font-size="120">Z</text><text x="215" y="740" font-size="86">z</text><text x="285" y="660" font-size="60">z</text></g><path stroke-width="14" d="M190 1010L120 1040M200 1060L150 1085"/>` },
  // Look closely.
  zero: { top: 750, draw: () => `<path stroke-width="14" d="M96 820H320M96 900H280M96 980H290M760 820H984M800 900H984M790 980H940"/><path style="stroke:var(--hot)" stroke-width="58" d="M680 1055L770 1115"/><circle class="s" cx="540" cy="940" r="170" stroke-width="26"/><text class="b n" x="540" y="990" text-anchor="middle" font-size="138" font-weight="800">0%</text>` },
  // One sock, and where the other one should be.
  socks: { top: 560, draw: () => `${at(130, 620, 1, '<path class="h" d="M0 0H170V220C170 290 330 290 350 380C365 450 310 480 250 480H90C20 480 0 430 0 370z"/><path d="M0 90H170M170 250C120 280 110 330 130 380M250 480C250 430 290 390 345 390"/>')}<path transform="translate(590 620)" stroke-dasharray="36 38" d="M0 0H170V220C170 290 330 290 350 380C365 450 310 480 250 480H90C20 480 0 430 0 370z"/>` },
  // Two people under one cape, its end on the seat and both wheels free: all you see of the second is a foot.
  underponcho: { top: 430, ground: 1110, draw: () => `<path d="${drops([[90, 480], [260, 470], [60, 700], [120, 900], [900, 470], [1010, 640], [960, 800], [740, 450], [1040, 950]])}"/>${at(230, 1100, 1.02, scooter)}<path class="h" d="M425 850V1062H555C562 1050 555 1024 515 1020V850z"/><path class="s" d="M500 650C600 640 660 720 720 790C700 830 660 830 640 860C660 920 650 970 630 1000C590 985 560 950 540 900C460 880 370 850 280 800C245 790 240 750 250 700C262 650 240 600 262 555C290 495 390 495 418 555C432 590 428 640 425 680C445 660 470 650 500 650z"/><path stroke-width="14" d="M425 680C440 740 440 800 470 850M330 730C335 770 350 800 380 825M540 760C560 820 550 870 560 910"/>${at(530, 575, 0.4, helmetShell, 0, 20)}` },
  // The day it ran out, and the day after.
  calendar: { top: 860, draw: () => `<g transform="translate(142 325) scale(.72)" stroke-width="26">${[[110, 's', 'M160 60l50 50 90 -100'], [585, 'h', 'M150 0L290 130M290 0L150 130']].map(([x, c, d], i) => `<g transform="translate(${x} 790)"><rect class="${c}" width="410" height="310" rx="36"/><path class="b" d="M0 90V36A36 36 0 0 1 36 0H374A36 36 0 0 1 410 36V90z"/><path stroke-width="24" d="M110 -26V30M300 -26V30"/><path ${i ? 'style="stroke:#16181D"' : ''} stroke-width="34" transform="translate(-20 130)" d="${d}"/></g>`).join('')}</g>` },
  // The street under water.
  sunkhouse: { top: 752, ground: 1120, draw: () => `<path class="s" d="M330 920V1130H730V920"/><path class="b" d="M270 925L530 775L790 925z"/><path d="M430 1000h64M566 1000h64" stroke-width="56" stroke-linecap="butt"/><path d="M930 1080V900"/><path class="b" d="${waves(1070)}"/><path class="h" d="M930 780L845 920H1015z"/><path style="stroke:#16181D" stroke-width="16" d="M930 832v38M930 893h.01"/>` },
  // A paper so long that its beginning is out of sight, and one small button.
  contract: { bottom: 690, draw: () => `<path class="s" d="M210 -30H870V600C870 650 830 660 790 640H290C240 660 210 650 210 600z"/><path stroke-width="14" d="M290 40H790M290 100H740M290 160H790M290 220H680M290 280H790M290 340H760M290 400H600"/><rect class="h" x="290" y="470" width="330" height="116" rx="58"/><text class="n" x="455" y="546" text-anchor="middle" font-size="54" font-weight="800" ${dark}>Setuju</text><path class="w" transform="translate(570 520) rotate(-12)" d="M0 0L36 150L70 104L124 98z"/>` },
  // What is in it at the end of the day? The answer is in the caption.
  guess: { top: 540, draw: () => `<g transform="rotate(-4 540 700)"><rect class="h" x="230" y="580" width="600" height="330" rx="24"/><text class="n" ${dark} x="530" y="716" text-anchor="middle" font-size="130" font-weight="800">Rp ?</text></g><path class="s" d="M130 816a44 44 0 0 1 44 -44H906a44 44 0 0 1 44 44V1066a44 44 0 0 1 -44 44H174a44 44 0 0 1 -44 -44z"/><path stroke-width="10" stroke-dasharray="28 28" d="M180 826H900M180 1056H900"/><path class="w" d="M950 870H800a60 60 0 0 0 0 120H950z"/><circle class="b" cx="806" cy="930" r="14"/>` },
};

// A scene fills the card behind the text: the text stands above `top`, or below `bottom` when the drawing hangs from the upper edge.
const scene = (post) => {
  const c = theme(post);
  const { top, bottom, ground, footOnLine = ground, draw } = scenes[post.art];
  const title = `<div style="font-size:44px;font-weight:600;opacity:.85">${post.small}</div>
<div style="font-size:${post.size ?? 100}px;font-weight:800;line-height:1.08;letter-spacing:-.02em;text-wrap:balance;margin-top:28px">${post.big}</div>${post.rows ? `<div style="margin-top:36px">${table(post.rows, c.fg)}</div>` : ''}`;
  return `<style>svg.scene{position:absolute;inset:0;--bg:${c.bg};--fg:${c.fg};--line:${c.line};--soft:${c.soft};--hot:#FFB52E;stroke:var(--line);stroke-width:20;stroke-linecap:round;stroke-linejoin:round;fill:none;font-family:'Noto Sans'}
.s{fill:var(--soft)}.b{fill:var(--line)}.w{fill:var(--bg)}.h{fill:var(--hot)}.n{stroke:none}</style>
<body style="margin:0;position:relative;width:1080px;height:1350px;overflow:hidden;box-sizing:border-box;padding:96px;display:flex;flex-direction:column;font-family:'Noto Sans','Inter',sans-serif;background:${c.bg};color:${c.fg}">
<svg class="scene" viewBox="0 0 1080 1350" width="1080" height="1350">${draw(post)}${ground ? `<path class="b n" d="M0 ${ground}H1080V1350H0z"/>` : ''}</svg>
<div style="flex:1;position:relative;display:flex;flex-direction:column;${bottom ? 'justify-content:flex-end;padding-bottom:52px' : ''}"><div id="title" data-top="${top ?? 1350}" data-bottom="${bottom ?? 0}">${title}</div></div>
${footOnLine ? footer(c.bg, c.line, post.foot, c.bg) : footer(c.mark, c.bg, post.foot)}</body>`.replace(/Rp (?=\d)/g, 'Rp&nbsp;');
};

// A table with one of the app's icons on every row: "art" is then the list of their names.
arts.rows = ({ art, rows, bg, blue }) => `<div style="display:grid;gap:20px">${rows.map(([a, b], i) => `<div style="display:flex;align-items:center;gap:28px;padding:${rows.length > 3 ? 26 : 34}px 36px;border-radius:32px;background:${bg === 'white' || !(bg || blue) ? '#EEF0FF' : '#fff'};color:#16181D;font-size:42px;font-weight:600">${icon(art[i], 60)}<span style="flex:1">${a}</span><b style="font-size:${/^\d+$/.test(b) ? 68 : 42}px;white-space:nowrap">${b}</b></div>`).join('')}</div>`;

const instagram = (post) => {
  const { bg, fg, mark } = theme(post);
  const title = `<div style="font-size:${post.size ?? 100}px;font-weight:800;line-height:1.08;letter-spacing:-.02em">${post.big}${post.text ? `<div style="font-size:${post.mark ? 54 : 44}px;font-weight:400;line-height:1.35;letter-spacing:0;margin-top:${post.mark ? 32 : 20}px">${post.text}</div>` : ''}</div>`;
  const art = arts[Array.isArray(post.art) ? 'rows' : post.art](post);
  return `<body style="margin:0;position:relative;width:1080px;height:1350px;box-sizing:border-box;padding:96px;display:flex;flex-direction:column;font-family:'Noto Sans','Inter',sans-serif;background:${post.mark ? `linear-gradient(#2F3BD9,#2F3BD9) ${line[post.mark] ?? '0 970px/1080px'} 20px no-repeat ` : ''}${bg};color:${fg}">
<div style="font-size:44px;font-weight:600;opacity:.85">${post.small}</div>
<div style="flex:1;display:flex;flex-direction:column;gap:48px;${post.art === 'phone' ? 'padding-top:24px' : 'justify-content:center'}${post.mark ? ';padding-bottom:230px' : ''}">${title + art}</div>
${post.foot ? footer(mark, bg, post.foot) : ''}</body>`.replace(/Rp (?=\d)/g, 'Rp&nbsp;');
};

// The profile as it will look: pinned first, then newest first, three to a row, each cut to 3:4 from the centre.
const profile = () => `<body style="margin:0;display:grid;grid-template-columns:repeat(3,360px);gap:4px;background:#fff">${[...feed.filter((p) => !p.reel).reverse().sort((a, b) => !!b.pinned - !!a.pinned).map((p) => (p.slides ? `${p.file}-1` : p.make ? `ig-${p.when.slice(0, 10)}` : p.picture ?? p.file)), 'post-3', 'post-1'].map((f) => `<img src="${image(`${f}.jpg`)}" style="width:360px;height:480px;object-fit:cover;display:block">`).join('')}</body>`;

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 1080, height: 1350 } });
  const pages = posts.flatMap((p) => (p.slides ? p.slides.map((slide, i) => ({ ...p, ...slide, file: `${p.file}-${i + 1}` })) : p));
  for (const post of pages) {
    const name = post.file ?? post.date;
    await page.setContent(scenes[post.art] ? scene(post) : post.art ? instagram(post) : html(post));
    const right = await page.evaluate(() => Math.max(...[...document.querySelectorAll('body *:not(svg.scene, svg.scene *)')].map((e) => e.getBoundingClientRect().right)));
    const height = await page.evaluate(() => document.documentElement.scrollHeight);
    assert(right <= 985 && height <= 1350, `${name}: text does not fit`);
    const over = await page.evaluate(() => { const t = document.querySelector('#title'); const r = t?.getBoundingClientRect(); return t ? Math.max(r.bottom - t.dataset.top, t.dataset.bottom - r.top) : 0; });
    assert(over <= 0, `${name}: the text runs ${Math.ceil(over)}px into the drawing`);
    await page.screenshot({ path: `${__dirname}/${name}.jpg`, type: 'jpeg', quality: 95 });
    if (post.file) {
      const words = post.caption.split(/\s+/).length;
      assert(words >= 30 && words <= 90, `${name}: ${words} words in the caption`);
      console.log(name, words, 'words');
    } else console.log(post.date, post.date.startsWith('ig-') ? '' : Date.parse(`${post.date}T${post.time ?? '19:00'}:00+07:00`) / 1000);
  }
  if (grid) {
    await page.setViewportSize({ width: 1088, height: 1 });
    await page.setContent(profile());
    await page.screenshot({ path: grid, fullPage: true });
  }
  await browser.close();
})();

// Draws the reels to reel-<name>.mp4 (1080x1920, 30 frames a second, with sounds made below) and their cover, the frame at `cover` seconds, to reel-<name>.jpg.
// Everything that matters stays between y = 250 and 1500: Instagram covers the rest, and the profile shows only the middle.
// node reels.cjs [name] [seconds,seconds]   the second argument draws only those moments, as reel-<name>-<seconds>.jpg
const { chromium } = require('playwright');
const { spawn } = require('child_process');
const { once } = require('events');
const assert = require('assert');
const fs = require('fs');
const [only, moments] = process.argv.slice(2);
const FPS = 30;

const icons = fs.readFileSync(`${__dirname}/../../src/lib/Icon.svelte`, 'utf8');
const icon = (name, size, color) => `<svg viewBox="0 0 24 24" width="${size}" height="${size}" style="flex:none" fill="none" stroke="${color}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="${icons.match(new RegExp(`\\b${name}: "([^"]+)"`))[1]}"/></svg>`;
const logo = (mark, bg) => `<svg viewBox="0 0 1024 1024" width="112" height="112"><rect width="1024" height="1024" rx="235" fill="${mark}"/><path d="M340 240h380v120H480v110h210v120H480v194H340z" fill="${bg}"/></svg>`;
const end = (id, inner, foot) => `<div id="${id}" class="fill" style="background:#2F3BD9;color:#fff">${inner}<div class="at" style="top:1340px;display:flex;align-items:center;gap:32px;font-size:48px">${logo('#fff', '#2F3BD9')}<div><b>freejek.org</b><br><span style="opacity:.85;font-size:40px">${foot}</span></div></div></div>`;

const bubble = (id, mine, text, style = '') => `<div id="${id}" style="position:absolute;${mine ? 'right:100px;background:#FFB52E;border-radius:52px 52px 12px 52px' : 'left:80px;background:#fff;border-radius:52px 52px 52px 12px'};padding:36px 48px;color:#16181D;font-size:72px;font-weight:700;line-height:1.2;${style}">${text}</div>`;
// Headlines that take turns, h0 first; "turn" in the page switches them.
const heads = (list) => list.map((text, i) => `<div class="at big" id="h${i}" style="top:345px">${text}</div>`).join('');
const marker = (id) => `<div id="${id}" style="position:absolute;width:108px;height:108px;margin:-54px;border-radius:50%;background:#2F3BD9;border:8px solid #fff;box-shadow:0 6px 24px #0005;display:grid;place-items:center">${icon('bike', 64, '#fff')}</div>`;
// From the front: an open helmet with its strap closed under the chin, and a jacket.
const driver = (style) => `<svg viewBox="-160 -180 320 420" style="position:absolute;${style}" fill="#fff" stroke="#16181D" stroke-width="12" stroke-linejoin="round" stroke-linecap="round"><path fill="#2F3BD9" d="M-150 260C-150 120 -100 78 0 78C100 78 150 120 150 260z"/><path stroke="#fff" d="M0 110V240"/><path d="M-72 -70V-10C-72 45 -38 72 0 72C38 72 72 45 72 -10V-70z"/><path fill="none" d="M-26 24Q0 46 26 24"/><path stroke-width="18" d="M-28 -16h.01M28 -16h.01"/><path fill="none" stroke-width="9" d="M-86 -14C-84 44 -50 90 0 90C50 90 84 44 86 -14"/><path fill="#2F3BD9" d="M-102 -14V-66C-102 -200 102 -200 102 -66V-14H72V-58C40 -72 -40 -72 -72 -58V-14z"/></svg>`;
const person = (id, x, y, color) => `<g id="${id}" transform="translate(${x} ${y})" fill="${color}" stroke="#16181D" stroke-width="6"><path d="M-34 0C-34 -46 34 -46 34 0z"/><circle cy="-56" r="20"/></g>`;

const css = `*{box-sizing:border-box}body{margin:0;width:1080px;height:1920px;overflow:hidden;position:relative;background:#fff;color:#16181D;font-family:'Noto Sans',sans-serif}
.fill{position:absolute;inset:0;overflow:hidden}.at{position:absolute;left:80px;width:900px}.small{font-size:46px;font-weight:600;opacity:.85}.big{font-size:92px;font-weight:800;line-height:1.08;letter-spacing:-.02em}`;

// Our own sounds, computed: short, dry and quiet. Each is [seconds, (time, noise) => sample]; noise.hi hisses, noise.lo rustles.
const RATE = 44100, hit = (t, at, decay) => (t < at ? 0 : Math.exp((at - t) / decay)), swell = (t, long) => Math.sin((Math.PI * t) / long) ** 2;
const voices = {
  snip: [0.16, (t, n) => n.hi * (0.35 * hit(t, 0, 0.012) + 0.12 * swell(Math.min(t, 0.07), 0.07) + 1.1 * hit(t, 0.07, 0.007)) + 0.16 * Math.sin(2 * Math.PI * 3100 * t) * hit(t, 0.07, 0.018)],
  paper: [0.5, (t, n) => (0.5 * n.hi + 1.2 * n.lo) * swell(t, 0.5) * (0.55 + 0.45 * Math.sin(2 * Math.PI * 13 * t + 4 * Math.sin(2 * Math.PI * 5 * t)))],
  swipe: [0.55, (t, n) => (1.5 * n.lo + 0.12 * n.hi) * swell(t, 0.55)],
  tap: [0.12, (t, n) => 0.9 * Math.sin(2 * Math.PI * 170 * t) * hit(t, 0, 0.02) + 0.35 * n.hi * hit(t, 0, 0.002)],
  key: [0.05, (t, n) => 0.7 * n.hi * hit(t, 0, 0.003) + 0.25 * Math.sin(2 * Math.PI * 900 * t) * hit(t, 0, 0.006)],
  ding: [0.9, (t) => (0.3 * Math.sin(2 * Math.PI * 1047 * t) * hit(t, 0, 0.16) + 0.3 * Math.sin(2 * Math.PI * 1568 * t) * hit(t, 0.12, 0.2)) * Math.min(1, t / 0.004)],
  pop: [0.16, (t) => 0.8 * Math.sin(2 * Math.PI * (420 * t + 2200 * t * t)) * hit(t, 0, 0.035) * Math.min(1, t / 0.003)],
};
const soundtrack = (seconds, events) => {
  const out = new Float32Array(Math.ceil(seconds * RATE));
  let seed = 1;
  const white = () => (seed = (seed * 48271) % 2147483647) / 1073741823.5 - 1;
  for (const [name, at, gain = 1] of events) {
    const [long, voice] = voices[name];
    assert(at + long <= seconds, `${name} at ${at} runs past the end`);
    let last = 0, lo = 0;
    for (let i = 0; i < long * RATE; i++) {
      const w = white(), hi = (w - last) / 2;
      last = w; lo += 0.12 * (w - lo);
      out[Math.round(at * RATE) + i] += 0.45 * gain * voice(i / RATE, { hi, lo });
    }
  }
  assert(out.every((x) => Math.abs(x) < 0.9), 'the sound is too loud');
  return Buffer.from(Int16Array.from(out, (x) => x * 32767).buffer);
};

// Runs in the page: how far along we are between two moments, 0 to 1, easing out.
const helpers = `const $ = (id) => document.getElementById(id);
const part = (t, from, to) => { const x = Math.min(1, Math.max(0, (t - from) / (to - from))); return 1 - (1 - x) ** 3; };
const show = (id, on) => { $(id).style.opacity = on; };
const pop = (id, t, at) => { const k = part(t, at, at + 0.25); show(id, k); $(id).style.transform = 'scale(' + (0.8 + 0.2 * k) + ')'; };
const turn = (t, at) => at.forEach((from, i) => show('h' + i, t >= from && t < (at[i + 1] ?? 99) ? (i ? part(t, from, from + 0.25) : 1) : 0));
const wipe = (id, t, at) => { $(id).style.clipPath = 'inset(' + (100 - 100 * part(t, at, at + 0.5)) + '% 0 0 0)'; };
const rp = (n) => 'Rp\\u00a0' + Math.round(n).toLocaleString('id-ID');`;

// The union SPAI's example, the same as in instagram.json, ig-6.
const PAID = 15500, W = 920;
const cuts = [['Biaya aplikasi', 2500], ['Asuransi', 1000], ['Potongan 8%', 960]];
const kept = cuts.reduce((sum, [, n]) => sum - n, PAID);
assert.equal(kept, 11040);
assert.equal(Math.round(((PAID - kept) / PAID) * 100), 29);

const NOTE = 'Pagar hijau, sebelah warung bakso';
// When each cut falls; two snaps in the air come first.
const CUTS_AT = [1.2, 2.5, 3.8], SNAPS = [0.2, 0.6];

// Who stands on the street in "depan": x, on which side (1 is ours), after how many details they are still meant, and a yellow jacket.
const crowd = [[110, 0, 0], [215, 0, 0, 1], [395, 0, 1], [495, 0, 1], [600, 0, 1], [770, 0, 0], [870, 0, 0, 1], [110, 1, 0], [225, 1, 0], [430, 1, 2], [560, 1, 3, 1], [745, 1, 0], [850, 1, 0]];
assert.deepEqual([0, 1, 2, 3].map((n) => crowd.filter((p) => p[2] >= n).length), [13, 5, 2, 1]);

// What Freejek answers to a driver's five questions; the two amber ones are the bad news.
const answers = [['Ongkos Rp&nbsp;10.000, saya terima berapa?', 'Rp&nbsp;10.000'], ['Uangnya masuk kapan?', 'Langsung dari penumpang'], ['Order saya lewatkan, kena sanksi?', 'Nggak'], ['Ada asuransi kecelakaan?', 'Belum ada', 1], ['Ordernya banyak?', 'Belum, kami baru mulai', 1]];
const ASKED_AT = [2.4, 4.7, 6.9, 9, 11.1];

const reels = {
  ongkos: {
    seconds: 12.2,
    cover: 0,
    sound: [['snip', 0.13, 0.6], ['snip', 0.53, 0.6], ...CUTS_AT.flatMap((at) => [['snip', at - 0.07], ['paper', at + 0.05, 0.8]]), ['paper', 8.1, 1.1]],
    html: `<div class="at small" style="top:270px">Contoh dari serikat driver SPAI</div>
<div class="at big" id="ask" style="top:350px">Penumpang bayar<br>Rp&nbsp;15.500.<br>Driver terima<br>berapa?</div>
<div class="at big" id="gone" style="top:350px;opacity:0">Rp&nbsp;4.460<br>nggak sampai<br>ke driver.<br><span style="background:#FFB52E;display:inline-block;padding:0 24px;margin:14px 0 0 -24px;border-radius:20px">Itu 29%.</span></div>
<div id="note" style="position:absolute;left:80px;top:810px;height:230px;border:12px solid #2F3BD9;border-radius:28px;background:#EEF0FF;display:flex;align-items:center;padding-left:44px;font-size:104px;font-weight:800;color:#2F3BD9;letter-spacing:-.02em;white-space:nowrap"></div>
${cuts.map(([, n], i) => `<div id="cut${i}" style="position:absolute;top:810px;height:230px;width:${(n / PAID) * W}px;border:12px solid #2F3BD9;border-radius:20px;background:#FFB52E;opacity:0"></div>`).join('')}
<svg id="scissors" viewBox="-110 -230 220 260" width="220" height="260" style="position:absolute;top:638px" fill="none" stroke="#16181D" stroke-width="24" stroke-linecap="round"><g id="blades"><path d="M-46 14L52 -140M46 14L-52 -140"/><circle cx="-62" cy="-172" r="38"/><circle cx="62" cy="-172" r="38"/></g></svg>
<div class="at" style="top:1075px;font-size:50px">${cuts.map(([name, n], i) => `<div id="row${i}" style="display:flex;justify-content:space-between;padding:17px 0;border-bottom:3px solid #16181D33;opacity:0"><span>${name}</span><b>− Rp&nbsp;${n.toLocaleString('id-ID')}</b></div>`).join('')}</div>
<div class="at" id="source" style="top:1415px;font-size:36px;line-height:1.35;opacity:.75">SPAI di detikFinance, 9 Juli 2026, tanpa nama aplikasi.<br>Gojek dan Grab menyatakan potongannya 8%.</div>
${end('last', `<div class="at small" style="top:270px">Di Freejek</div><div class="at big" style="top:350px">Penumpang bayar<br>Rp&nbsp;15.500.<br>Driver terima<br>Rp&nbsp;15.500.</div><div id="whole" style="position:absolute;left:80px;top:810px;width:${W}px;height:230px;border-radius:28px;background:#fff;color:#2F3BD9;display:flex;align-items:center;padding-left:56px;font-size:104px;font-weight:800;letter-spacing:-.02em">Rp&nbsp;15.500</div><div class="at" style="top:1110px;font-size:76px;font-weight:800">Potongan 0%.</div><div class="at" style="top:1232px;font-size:36px;opacity:.85">Freejek belum menyediakan asuransi kecelakaan.</div>`, 'Ojek online nirlaba')}`,
    seek: `(t) => {
      const cuts = ${JSON.stringify(cuts.map(([, n]) => n))}, start = ${JSON.stringify(CUTS_AT)}, snaps = ${JSON.stringify(SNAPS)};
      let left = ${PAID};
      cuts.forEach((n, i) => {
        const p = part(t, start[i], start[i] + 0.9), el = $('cut' + i);
        const x = 80 + (left - n) / ${PAID} * ${W};
        el.style.left = x + 'px';
        el.style.opacity = t < start[i] ? 0 : 1 - part(t, start[i] + 0.3, start[i] + 0.75);
        el.style.transform = 'translate(' + 60 * p + 'px,' + (300 * p * p) + 'px) rotate(' + 24 * p + 'deg)';
        show('row' + i, part(t, start[i] + 0.55, start[i] + 0.9));
        left -= n * (t < start[i] ? 0 : 1);
      });
      // The scissors go to each cut, close, and leave after the last one.
      const spots = [0, 1, 2].map((i) => 80 + (${PAID} - cuts.slice(0, i + 1).reduce((a, b) => a + b, 0)) / ${PAID} * ${W});
      const x = spots[0] + (spots[1] - spots[0]) * part(t, 1.8, 2.3) + (spots[2] - spots[1]) * part(t, 3.1, 3.6);
      const close = (at, wide) => Math.max(0, 1 - Math.abs(t - at) / wide);
      const cut = Math.max(...start.map((at) => close(at, 0.25))), shut = Math.max(cut, ...snaps.map((at) => close(at, 0.14)));
      $('scissors').style.left = x - 110 + 'px';
      $('scissors').style.transform = 'translateY(' + (40 * cut - 1000 * part(t, 4.3, 4.9) ** 2) + 'px)';
      $('blades').setAttribute('transform', 'scale(' + (1 - 0.45 * shut) + ' 1)');
      const shown = cuts.reduce((sum, n, i) => sum - n * part(t, start[i], start[i] + 0.5), ${PAID});
      $('note').style.width = left / ${PAID} * ${W} + 'px';
      $('note').textContent = rp(shown);
      const g = part(t, 5, 5.3);
      show('ask', 1 - part(t, 4.85, 5)); show('gone', g);
      $('last').style.clipPath = 'inset(' + (100 - 100 * part(t, 8.15, 8.65)) + '% 0 0 0)';
      $('whole').style.width = 200 + ${W - 200} * part(t, 8.4, 9.2) + 'px';
    }`,
  },
  titik: {
    seconds: 12,
    cover: 1.2,
    sound: [['tap', 0.4, 1.1], ['pop', 0.6, 0.5], ['swipe', 1.6], ['swipe', 2.9], ['tap', 4.95], ...[...NOTE].map((c, i) => ['key', 6 + (i + 1) * (1.9 / NOTE.length), c === ' ' ? 0.35 : 0.55]), ['swipe', 8.9, 0.8], ['pop', 9.3], ['pop', 10, 1.1]],
    // The app keeps the pin in the middle of the screen; the map moves under it.
    html: `<div class="at small" style="top:270px">Pindahkan titik jemput sebelum pesan</div>
${[['h0', 'Driver nunggu di<br>jalan belakang?'], ['h1', 'Geser petanya.<br>Titiknya diam.'], ['h2', 'Pas di depan?<br>Jemput di sini.'], ['h3', 'Terakhir, tulis<br>patokannya.']].map(([id, text]) => `<div class="at big" id="${id}" style="top:345px">${text}</div>`).join('')}
<div style="position:absolute;left:110px;top:575px;width:860px;height:1500px;border:16px solid #16181D;border-radius:84px;overflow:hidden;background:#fff">
<svg id="map" viewBox="0 0 1200 1500" width="1200" height="1500" style="position:absolute" fill="none" stroke-linecap="round" stroke-linejoin="round" font-family="Noto Sans" font-size="34" font-weight="600"><path fill="#DDE1FC" d="M0 0H1200V1500H0z"/><g transform="rotate(-3 600 725)"><g stroke="#fff" stroke-width="84"><path d="M-60 600H1260M-60 850H1260M270 -60V1560M950 -60V1560"/></g><path stroke="#fff" stroke-width="40" d="M600 -60V600M560 850V1560"/>
<g fill="#C3C9F8"><path d="M340 660H470V790H340zM740 660H880V790H740zM350 380H540V530H350zM660 380H880V530H660zM350 920H500V1080H350zM640 920H880V1080H640z"/></g><g fill="#5B6170"><text x="680" y="612">Jalan belakang</text><text x="320" y="862">Jalan depan</text></g>
<path fill="#2F3BD9" stroke="#2F3BD9" stroke-width="16" d="M522 722L600 656L678 722V796H522z"/><path fill="#fff" d="M577 748h46v56h-46z"/><g id="kamu"><rect x="670" y="814" width="170" height="72" rx="36" fill="#FFB52E"/><text x="755" y="862" text-anchor="middle" fill="#16181D" font-weight="800">Kamu</text></g></g></svg>
<div id="pin" style="position:absolute;left:364px;top:220px;width:100px;height:100px;border-radius:50%;border:18px solid #fff;background:#2F3BD9;box-shadow:0 8px 28px #0006"></div>
<div style="position:absolute;left:0;right:0;top:600px;height:900px;border-radius:52px 52px 0 0;background:#fff;box-shadow:0 -10px 50px #10182833">
<div id="s1" style="padding:34px 48px"><b style="font-size:44px">Geser peta ke titik jemput</b><div id="place" style="margin-top:18px;padding:18px 32px;border-radius:28px;background:#F4F5F8;font-size:42px;font-weight:700"></div><div id="btn" style="margin-top:18px;padding:24px;border-radius:28px;background:#2F3BD9;color:#fff;text-align:center;font-size:44px;font-weight:700">Jemput di sini</div></div>
<div id="s2" style="position:absolute;top:34px;left:48px;right:48px;opacity:0"><span style="font-size:42px;color:#5B6170">Patokan (opsional)</span><div id="typed" style="margin-top:16px;height:184px;padding:26px 32px;border-radius:28px;border:5px solid #2F3BD9;font-size:46px;line-height:1.35;font-weight:600"></div></div></div></div>
<div id="finger" style="position:absolute;width:120px;height:120px;margin:-60px;border-radius:50%;background:#FFB52E;border:12px solid #fff;box-shadow:0 8px 30px #0005;opacity:0"></div>
${end('last', `<div style="position:absolute;left:80px;top:420px;padding:44px 56px;border-radius:56px 56px 56px 12px;background:#fff;color:#16181D;font-size:68px;font-weight:700" id="b1">Sesuai titik ya, Kak?</div><div style="position:absolute;right:100px;top:660px;padding:44px 56px;border-radius:56px 56px 12px 56px;background:#FFB52E;color:#16181D;font-size:68px;font-weight:700" id="b2">Sesuai, Pak.</div>`, 'Cek ongkos, nggak usah daftar')}`,
    seek: `(t) => {
      // Two swipes: the map goes up, so that the pin moves from the street behind the house to the one in front.
      // First the pin falls on the wrong street, then you stand on the other one.
      const fall = Math.min(1, t / 0.4), k = part(t, 0.6, 0.75) * (1 + 0.25 * Math.sin(Math.PI * part(t, 0.65, 0.95)));
      $('pin').style.transform = 'translateY(' + (-340 * (1 - fall * fall) - 22 * Math.sin(Math.PI * Math.min(1, Math.max(0, (t - 0.4) / 0.14)))) + 'px)';
      $('kamu').setAttribute('transform', 'translate(755 850) scale(' + k + ') translate(-755 -850)');
      const a = part(t, 1.6, 2.5), b = part(t, 2.9, 3.8), up = 125 * a + 125 * b;
      $('map').style.left = -186 + 14 * Math.sin(up / 250 * Math.PI) + 'px'; $('map').style.top = -330 - up + 'px';
      $('place').textContent = b > 0.9 ? 'Jalan depan' : a > 0 ? 'Mencari alamat…' : 'Jalan belakang';
      const f = $('finger'), tap = part(t, 4.5, 4.85);
      const swipe = t < 2.7 ? a : b;
      f.style.left = 830 - 20 * tap + 'px';
      f.style.top = (t < 4.1 ? 1070 - 125 * swipe : 1070 + 405 * tap) + 'px';
      const on = Math.min(part(t, 1.3, 1.5), 1 - part(t, 2.5, 2.65)) + Math.min(part(t, 2.7, 2.9), 1 - part(t, 3.8, 4)) + Math.min(part(t, 4.15, 4.4), 1 - part(t, 5.3, 5.5));
      show('finger', Math.min(1, on));
      f.style.transform = 'scale(' + (t > 4.95 && t < 5.15 ? 0.8 : 1) + ')';
      $('btn').style.background = t > 4.95 && t < 5.25 ? '#1D269C' : '#2F3BD9';
      const heads = [0, 1.3, 4, 5.6, 99];
      for (let i = 0; i < 4; i++) show('h' + i, t >= heads[i] && t < heads[i + 1] ? (i ? part(t, heads[i], heads[i] + 0.25) : 1) : 0);
      const s = part(t, 5.4, 5.7); show('s1', 1 - s); show('s2', s);
      const text = '${NOTE}', n = Math.floor(text.length * Math.min(1, Math.max(0, (t - 6) / 1.9)));
      $('typed').textContent = text.slice(0, n) + (t < 8 && Math.floor(t * 2.5) % 2 ? '|' : '');
      $('last').style.clipPath = 'inset(' + (100 - 100 * part(t, 8.9, 9.4)) + '% 0 0 0)';
      show('b1', part(t, 9.3, 9.5)); show('b2', part(t, 10, 10.2));
    }`,
  },
  depan: {
    seconds: 16.2,
    cover: 1.2,
    sound: [['pop', 0.6], ['swipe', 2.5, 0.7], ['pop', 3.1], ['pop', 5.4], ['pop', 7.7], ['swipe', 9.7, 0.6], ['pop', 11], ['swipe', 12, 0.7]],
    html: `<svg viewBox="0 0 1080 1920" width="1080" height="1920" style="position:absolute" font-family="Noto Sans" font-size="38" font-weight="700" text-anchor="middle"><path fill="#DDE1FC" d="M0 0H1080V1920H0z"/><path fill="#fff" d="M0 1060H1080V1270H0z"/><path stroke="#C3C9F8" stroke-width="8" stroke-dasharray="46 40" d="M0 1165H1080"/>
<g fill="#C3C9F8"><path d="M-20 830H290V975H-20zM340 830H660V975H340zM710 830H1100V975H710zM-20 1345H290V1540H-20zM340 1345H660V1540H340zM710 1345H1100V1540H710zM-20 1620H1100V1940H-20z"/></g><g fill="#16181D"><text x="140" y="916">Minimarket</text><text x="500" y="916">Warung bakso</text><text x="860" y="916">Bank</text><text x="140" y="1456">Sekolah</text><text x="500" y="1456">Apotek</text><text x="830" y="1456">Laundry</text></g>
${crowd.map(([x, ours, , yellow], i) => person(`p${i}`, x, ours ? 1335 : 1052, yellow ? '#FFB52E' : '#fff')).join('')}</svg>
<div id="chat">${bubble('b0', 1, 'Saya di depan ya, Pak.', 'top:300px')}${bubble('b1', 0, 'Depan mana, Kak?', 'top:500px')}</div>
<div id="write"><div class="at small" style="top:270px">Tambahin tiga hal ini</div>${[['Patokannya', 'Dekat warung bakso,'], ['Sisi jalannya', 'di seberangnya, depan apotek,'], ['Yang kamu pakai', 'jaket kuning.']].map(([label, text], i) => `<div class="at" id="w${i}" style="top:${352 + i * 148}px"><span style="background:#2F3BD9;color:#fff;font-size:36px;font-weight:600;padding:6px 20px;border-radius:14px">${i + 1}. ${label}</span><div style="font-size:60px;font-weight:800;letter-spacing:-.02em;margin-top:6px;white-space:nowrap">${text}</div></div>`).join('')}</div>
${marker('bike')}${bubble('seen', 0, 'Kelihatan, Kak!', 'left:545px;top:1046px;font-size:44px;padding:22px 34px;border-radius:36px 36px 36px 8px;background:#2F3BD9;color:#fff')}
${end('last', `<div class="at small" style="top:270px">Simpan, tinggal ganti isinya</div>${bubble('copy', 1, 'Saya dekat<br><u>warung bakso</u>,<br>di seberangnya,<br>depan <u>apotek</u>.<br>Jaket <u>kuning</u>, Pak.', 'left:80px;right:140px;top:380px;font-size:80px;line-height:1.4;text-underline-offset:14px;padding:56px 60px')}`, 'Ojek online nirlaba')}`,
    seek: `(t) => {
      const found = [3.1, 5.4, 7.7], crowd = ${JSON.stringify(crowd)};
      pop('b1', t, 0.6);
      const writing = part(t, 2.5, 2.9);
      show('chat', 1 - writing); show('write', writing);
      found.forEach((at, i) => pop('w' + i, t, at));
      // Every detail leaves fewer people it could be.
      crowd.forEach(([, , steps], i) => show('p' + i, steps < 3 ? 1 - 0.88 * part(t, found[steps] + 0.3, found[steps] + 0.7) : 1));
      // The driver comes on our side: traffic keeps left, so towards the left here.
      $('bike').style.left = 1160 - 510 * part(t, 9.6, 10.9) + 'px'; $('bike').style.top = '1212px'; $('bike').firstElementChild.style.transform = 'scaleX(-1)';
      pop('seen', t, 11);
      wipe('last', t, 12);
    }`,
  },
  seberang: {
    seconds: 16.8,
    cover: 1.7,
    sound: [['swipe', 0.1, 0.6], ['pop', 1.2], ['pop', 2.9, 0.6], ['pop', 5.5, 0.6], ['tap', 6.4], ['swipe', 8.1, 0.7], ['swipe', 8.8, 0.5], ['swipe', 11, 0.8], ['tap', 11.7], ['swipe', 12, 0.5], ['swipe', 13.2, 0.7]],
    html: `<svg viewBox="0 0 1080 1920" width="1080" height="1920" style="position:absolute" font-family="Noto Sans" font-size="38" font-weight="700" text-anchor="middle"><path fill="#fff" d="M0 0H1080V1920H0z"/><path fill="#DDE1FC" d="M0 700H1080V1920H0z"/>
<path fill="#C3C9F8" d="M-20 700H250V840H-20zM300 700H640V840H300zM690 700H1100V840H690zM-20 1330H330V1940H-20zM380 1330H720V1940H380zM770 1330H1100V1940H770z"/><g fill="#5B6170"><text x="155" y="1500">Gedung</text><text x="550" y="1500">Gedung</text></g>
<path fill="#fff" d="M0 875H1080V1015H0zM0 1045H1080V1185H0zM770 1010H900V1050H770z"/><path fill="#8A93EE" d="M-20 1015H770V1045H-20zM900 1015H1100V1045H900z"/>
<g stroke="#C3C9F8" stroke-width="6" stroke-dasharray="40 40"><path d="M0 945H1080M0 1115H1080"/></g>
<circle id="blur" cx="450" cy="1220" r="100" fill="#FFB52E55" stroke="#FFB52E" stroke-width="8"/><path id="trail" d="M330 945H790a85 85 0 0 1 0 170H580" fill="none" stroke="#FFB52E" stroke-width="20" stroke-linecap="round" pathLength="1" stroke-dasharray="1"/>
${person('kamu', 450, 1262, '#FFB52E')}<g id="pin" fill="#2F3BD9" stroke="#fff" stroke-width="16"><path d="M0 0C-95 -115 -130 -170 -130 -235a130 130 0 0 1 260 0C130 -170 95 -115 0 0z"/><circle fill="#fff" cy="-235" r="46"/></g></svg>
<div style="position:absolute;left:512px;top:1206px;padding:4px 26px;border-radius:30px;background:#FFB52E;font-size:38px;font-weight:800">Kamu</div>
<div class="at small" style="top:270px">Titik jemput ojol</div>${heads(['<span style="font-size:104px">Kenapa drivernya<br>di seberang?</span>', 'Tebakan HP bisa<br>meleset 5 meter.', 'Dekat gedung<br>tinggi, bisa<br>lebih jauh.', 'Jadinya driver<br>harus muter.', 'Sebelum pesan,<br>geser titiknya<br>ke sisimu.'])}
${marker('bike')}${bubble('here', 0, 'Saya di titik, Kak.', 'left:400px;top:752px;font-size:48px;padding:20px 36px;border-radius:36px 36px 36px 8px;background:#2F3BD9;color:#fff')}
<div id="finger" style="position:absolute;width:110px;height:110px;margin:-55px;border-radius:50%;background:#FFB52E;border:12px solid #fff;box-shadow:0 8px 30px #0005"></div>
${end('last', `<div class="at small" style="top:270px">Jalannya dua arah? Tulis juga</div>${bubble('copy', 1, 'Saya di sisi yang ke arah <u>stasiun</u>, Pak.', 'left:80px;right:140px;top:380px;font-size:92px;line-height:1.3;text-underline-offset:14px;padding:56px 60px')}`, 'Ojek online nirlaba')}`,
    seek: `(t) => {
      turn(t, [0, 2.6, 5.2, 7.8, 10.6]);
      // 20 pixels are a metre here. First 5 metres, then far enough for the other side.
      $('blur').setAttribute('r', 100 * part(t, 2.8, 3.4) + 235 * part(t, 5.4, 6.1));
      show('blur', part(t, 2.8, 3) * (1 - part(t, 7.8, 8.1)));
      // The pin falls where the phone thinks you are; later a finger brings it to your side.
      const fall = Math.min(1, Math.max(0, (t - 6) / 0.4)), drag = part(t, 11, 11.7);
      $('pin').setAttribute('transform', 'translate(' + (450 + 130 * drag) + ' ' + (940 - 120 * (1 - fall * fall) + 240 * drag) + ') scale(.42)');
      show('pin', fall ? 1 : 0);
      $('finger').style.left = 450 + 130 * drag + 'px'; $('finger').style.top = 842 + 240 * drag + 'px';
      show('finger', Math.min(part(t, 10.7, 10.9), 1 - part(t, 11.8, 12)));
      // The driver: to the pin, then all the way round, and at last straight to you. Traffic keeps left.
      const round = part(t, 8.1, 9.9), trail = $('trail'), at = trail.getPointAtLength(round * trail.getTotalLength());
      trail.style.strokeDashoffset = 1 - round; show('trail', t < 10.6 ? round > 0 ? 1 : 0 : 0);
      const direct = t >= 10.6, x = direct ? 1160 - 470 * part(t, 11.9, 12.8) : t < 8.1 ? 90 + 240 * part(t, 0, 1.1) : at.x;
      $('bike').style.left = x + 'px'; $('bike').style.top = (direct ? 1115 : t < 8.1 ? 945 : at.y) + 'px';
      $('bike').firstElementChild.style.transform = direct || at.y > 1030 ? 'scaleX(-1)' : '';
      pop('here', t, 1.2); if (t > 2.6) show('here', 1 - part(t, 2.6, 2.8));
      wipe('last', t, 13.2);
    }`,
  },
  nama: {
    seconds: 16,
    cover: 1.2,
    sound: [['pop', 0.7], ['pop', 2.5, 0.8], ['pop', 2.8, 0.8], ['pop', 3.1, 0.8], ['pop', 5.1], ['pop', 6.2], ['tap', 8.6], ['tap', 9.7], ['key', 10.8, 1.2], ['key', 10.87, 1.2], ['swipe', 12.4, 0.7]],
    html: `<div class="fill" style="background:#EEF0FF"></div><div class="at small" style="top:270px">Sebelum naik ojol</div>${heads(['<span style="font-size:106px">Jangan sebut<br>namamu duluan.</span>', 'Jaketnya sama.<br>Siapa aja bisa<br>jawab iya.', 'Tanya<br>begini aja:', 'Terus cek<br>tiga ini.'])}
<div id="wrong">${bubble('a0', 1, 'Pak, buat Dewi ya?', 'top:690px')}${driver('left:80px;top:930px;width:470px')}${bubble('a1', 0, 'Iya.', 'left:550px;top:900px;font-size:92px')}</div>
<div id="many">${[0, 1, 2].map((i) => driver(`left:${70 + i * 290}px;top:950px;width:275px`) + bubble(`c${i}`, 0, 'Iya.', `left:${150 + i * 290}px;top:800px;font-size:64px;padding:24px 40px`)).join('')}</div>
<div id="right">${bubble('d0', 1, 'Jemput siapa, Pak?', 'top:690px')}${driver('left:80px;top:930px;width:470px')}${bubble('d1', 0, 'Dewi.', 'left:550px;top:900px;font-size:92px')}<div id="d2" style="position:absolute;left:570px;top:1130px;width:370px;font-size:48px;line-height:1.3;font-weight:600">Nama pemesan ada di aplikasi drivermu.</div></div>
${[['Pelatnya', 'sama dengan di aplikasi'], ['Mukanya', 'sama dengan fotonya'], ['Tali helmmu', 'dikunci sampai klik']].map(([a, b], i) => `<div id="e${i}" style="position:absolute;left:80px;top:${660 + i * 240}px;width:860px;height:206px;border-radius:44px;background:#fff;display:flex;align-items:center;gap:36px;padding-left:40px"><div id="t${i}" style="width:104px;height:104px;border-radius:50%;background:#2F3BD9;display:grid;place-items:center">${icon('check', 72, '#fff')}</div><div><b style="font-size:66px;line-height:1.15">${a}</b><div style="font-size:48px">${b}</div></div></div>`).join('')}
${end('last', `<div class="at big" style="top:440px;font-size:124px">Cocok semua?<br>Baru naik.</div><div class="at" style="top:800px;font-size:58px;line-height:1.35">Ada yang beda? Jangan naik.<br>Batalkan, terus laporkan<br>di aplikasinya.</div>`, 'Ojek online nirlaba')}`,
    seek: `(t) => {
      turn(t, [0, 2.3, 4.8, 8]);
      const between = (id, from, to) => show(id, Math.min(from ? part(t, from, from + 0.25) : 1, 1 - part(t, to - 0.15, to)));
      between('wrong', 0, 2.3); between('many', 2.3, 4.8); between('right', 4.8, 8);
      pop('a1', t, 0.7);
      [0, 1, 2].forEach((i) => { pop('c' + i, t, 2.5 + 0.3 * i); pop('e' + i, t, 8 + 0.12 * i); pop('t' + i, t, [8.6, 9.7, 10.8][i]); });
      pop('d0', t, 5.1); pop('d1', t, 6.2); show('d2', part(t, 6.7, 6.95));
      wipe('last', t, 12.4);
    }`,
  },
  bukti: {
    seconds: 15.4,
    cover: 0.6,
    sound: [['pop', 0.15, 0.8], ['paper', 1.9, 0.9], ...[0, 1, 2, 3, 4, 5].map((i) => ['key', 5 + i * 0.13, 0.7]), ['tap', 7], ['paper', 8.4, 0.7], ['ding', 9.4], ['swipe', 11.2, 0.7]],
    html: `<div class="fill" style="background:#FFB52E"></div><div class="at small" id="where" style="top:270px"></div>${heads(['<span style="font-size:120px">Sudah dibayar?</span>', 'Belum tentu.<br>Ini cuma gambar.', 'Angkanya bisa<br>diedit.', 'Bisa juga bukti<br>yang kemarin.', 'Lihat HP Anda<br>sendiri.'])}
<div id="phone" style="position:absolute;left:250px;top:600px;width:580px;height:980px;border:18px solid #16181D;border-radius:80px;background:#C3C9F8"></div>
<div id="proof" style="position:absolute;left:268px;top:618px;width:544px;height:944px;border-radius:62px;background:#fff;text-align:center;padding-top:110px">
<div id="ok" style="width:190px;height:190px;margin:0 auto;border-radius:50%;background:#2F3BD9;display:grid;place-items:center">${icon('check', 130, '#fff')}</div><div style="font-size:44px;font-weight:600;margin-top:36px">Pembayaran berhasil</div>
<div style="margin-top:12px"><span id="sum" style="display:inline-block;font-size:92px;font-weight:800;letter-spacing:-.02em;padding:0 22px;border-radius:20px;white-space:nowrap"></span></div><div style="margin-top:44px"><span id="day" style="display:inline-block;font-size:48px;font-weight:600;padding:8px 26px;border-radius:20px"></span></div></div>
<div id="own" style="position:absolute;left:250px;top:600px;width:580px;height:980px;border:18px solid #2F3BD9;border-radius:80px;background:#fff;overflow:hidden"><div style="position:absolute;top:470px;width:100%;text-align:center;font-size:42px;font-weight:600;color:#5B6170">HP Anda</div><div id="news" style="position:absolute;left:28px;right:28px;top:60px;padding:32px 34px;border-radius:40px;background:#FFB52E"><div style="display:flex;align-items:center;gap:18px;font-size:42px;font-weight:600">${icon('bell', 56, '#16181D')}Uang masuk</div><b style="font-size:84px;letter-spacing:-.02em">Rp&nbsp;15.500</b></div></div>
${end('last', `<div class="at small" style="top:270px">Sungkan? Saran dari Bank Indonesia:</div>${bubble('say', 0, 'Sebentar, saya<br>cek notifikasinya<br>dulu, ya.', 'top:380px;width:860px;font-size:86px;line-height:1.35;padding:56px 60px')}<div class="at" style="top:1000px;font-size:50px;line-height:1.4">Notifikasinya nggak muncul?<br>Buka riwayat transaksi di HP Anda.</div>`, 'Sumber: Bank Indonesia, 2026')}`,
    seek: `(t) => {
      turn(t, [0, 1.9, 4, 6.5, 8.6]);
      $('where').textContent = t < 1.9 ? 'Penumpang menunjukkan ini' : t < 8.6 ? 'Bukti bayar QRIS di HP penumpang' : 'Tunggu notifikasinya';
      if (t < 0.5) $('ok').style.transform = 'scale(' + (1 + 0.25 * Math.sin(Math.PI * Math.min(1, t / 0.4))) + ')';
      // The screen comes off: it was a picture all along. Then somebody writes in it.
      const off = part(t, 1.9, 2.5), gone = part(t, 8.4, 8.9);
      $('proof').style.transform = 'translate(' + (-20 * off - 1300 * gone) + 'px,' + 20 * off + 'px) rotate(' + (-7 * off - 14 * gone) + 'deg) scale(' + (1 - 0.06 * off) + ')';
      $('proof').style.boxShadow = '0 24px 70px rgba(16,24,40,' + 0.4 * off + ')'; $('proof').style.borderRadius = 62 - 44 * off + 'px';
      const typed = '15.500', n = Math.floor(Math.min(6, Math.max(0, (t - 5) / 0.13 + 1)));
      const writing = t >= 4.1 && t < 6.5;
      $('sum').textContent = 'Rp\\u00a0' + (t < 4.1 ? typed : t < 4.8 ? '1.000' : typed.slice(0, n)) + (writing && Math.floor(t * 2.5) % 2 ? '|' : '');
      $('sum').style.background = writing ? '#FFB52E' : 'none';
      $('day').textContent = t < 7 ? 'Hari ini, 19.04' : 'Kemarin, 19.04'; $('day').style.background = t >= 7 && t < 8.6 ? '#FFB52E' : '#F4F5F8';
      show('phone', 1 - gone); $('own').style.top = 600 + 1400 * (1 - part(t, 8.6, 9.1)) + 'px';
      const n2 = part(t, 9.4, 9.7); show('news', n2); $('news').style.transform = 'translateY(' + -120 * (1 - n2) + 'px)';
      wipe('last', t, 11.2);
    }`,
  },
  ban: {
    seconds: 16.6,
    cover: 2.3,
    sound: [['swipe', 0.2, 0.7], ['swipe', 0.9, 0.5], ['tap', 2.2], ['pop', 3.3], ['pop', 5.7], ['pop', 6.7], ['pop', 9], ['swipe', 12.2, 0.7]],
    html: `<div class="fill" style="background:#EEF0FF"></div>
<svg viewBox="0 0 1080 1920" width="1080" height="1920" style="position:absolute" font-family="Noto Sans" font-weight="800"><defs><path id="wall" d="M0 326A326 326 0 1 1 .1 326"/></defs><g id="wheel"><circle r="430" fill="#16181D"/><circle r="426" fill="none" stroke="#EEF0FF" stroke-width="8" stroke-dasharray="6 38.6"/><circle r="282" fill="#EEF0FF" stroke="#2F3BD9" stroke-width="26"/><g stroke="#2F3BD9" stroke-width="40" stroke-linecap="round">${[0, 72, 144, 216, 288].map((turn) => `<path transform="rotate(${turn})" d="M0 -70V-262"/>`).join('')}</g><circle r="70" fill="#2F3BD9"/><circle r="22" fill="#fff"/>
<g fill="#fff" font-size="58" text-anchor="middle"><text><textPath href="#wall" startOffset="50%"><tspan fill="#9AA0B0">DOT</tspan> <tspan id="code">4721</tspan></textPath></text><g fill="#9AA0B0" font-size="44"><text transform="rotate(180)"><textPath href="#wall" startOffset="50%">90/90-14 M/C 46P</textPath></text><text transform="rotate(95)"><textPath href="#wall" startOffset="50%">TUBELESS</textPath></text><text transform="rotate(265)"><textPath href="#wall" startOffset="50%">TUBELESS</textPath></text></g></g></g></svg>
<div class="at small" id="where" style="top:270px"></div>${heads(['<span style="font-size:112px">Beli ban baru?<br>Cek angka ini<br>dulu.</span>', 'Empat angka<br>di dinding ban.', 'Itu minggu dan<br>tahun dibuatnya.', 'Katanya baru.<br>Umurnya sudah<br>lewat 5 tahun.'])}
${[['47', 'minggu ke-47'], ['21', 'tahun 2021']].map(([a, b], i) => `<div id="c${i}" style="position:absolute;left:${80 + i * 440}px;top:1130px;width:410px;padding:26px 0 34px;border-radius:44px;background:#FFB52E;text-align:center"><b style="font-size:150px;line-height:1.1">${a}</b><div style="font-size:50px;font-weight:700">${b}</div></div>`).join('')}
<div id="tip" style="position:absolute;left:80px;top:1110px;width:850px;padding:44px 50px;border-radius:44px;background:#fff;font-size:60px;font-weight:700;line-height:1.3">Bisa jadi itu stok lama. Minta yang lebih muda sebelum dipasang.</div>
${end('last', `<div class="at big" style="top:360px;font-size:104px">Ban Anda yang<br>sekarang, buatan<br>tahun berapa?</div><div class="at" style="top:760px;font-size:58px;line-height:1.35;font-weight:600">Tulis empat angkanya<br>di komentar.</div><div class="at" style="top:980px;font-size:48px;line-height:1.4">Nggak ketemu? Lihat sisi satunya,<br>kodenya sering cuma di satu sisi.</div>`, 'Sumber: GridOto dan Moladin')}`,
    seek: `(t) => {
      turn(t, [0, 2.6, 5.4, 8.8]);
      $('where').textContent = t < 2.6 ? 'Sebelum dipasang' : t < 5.4 ? 'Biasanya di ujung kode DOT' : 'Contoh: kode 4721';
      // It rolls to a stop with the code on top, and comes closer.
      const near = part(t, 2.6, 3.3);
      $('wheel').setAttribute('transform', 'translate(' + (540 - 110 * near) + ' ' + (1180 + 390 * near) + ') scale(' + (1 + 0.9 * near) + ') rotate(' + -520 * (1 - part(t, -0.3, 2.3)) + ')');
      $('code').style.fill = t > 3.3 ? '#FFB52E' : '#fff';
      [0, 1].forEach((i) => { pop('c' + i, t, 5.7 + i); if (t > 8.8) show('c' + i, 1 - part(t, 8.8, 9)); });
      pop('tip', t, 9);
      wipe('last', t, 12.2);
    }`,
  },
  tanya: {
    seconds: 17.8,
    cover: 1,
    sound: [['pop', 0.45], ...ASKED_AT.flatMap((at) => [['key', at, 0.8], ['pop', at + 0.9, 0.8]]), ['swipe', 13.6, 0.7]],
    html: `<div id="ask" class="fill" style="background:#FFB52E"><div class="at small" style="top:270px">Untuk driver</div><div class="at big" style="top:380px;font-size:124px">Mau daftar<br>aplikasi<br>ojol baru?</div><div class="at big" style="top:860px;font-size:124px"><span id="five" style="display:inline-block;background:#16181D;color:#fff;padding:14px 36px 30px;margin-left:-36px;border-radius:36px">Tanya lima<br>hal ini dulu.</span></div></div>
<div id="list" class="fill" style="background:#EEF0FF"><div class="at small" style="top:270px">Lima pertanyaan buat aplikasi baru</div><div class="at" style="top:336px;font-size:72px;font-weight:800;letter-spacing:-.02em">Freejek jawab duluan.</div>
${answers.map(([q, a, bad], i) => `<div id="q${i}" class="at" style="top:${470 + i * 204}px;height:184px;width:860px;border-radius:36px;background:#fff;padding:22px 36px"><div style="font-size:40px;font-weight:600;white-space:nowrap">${q}</div><div id="a${i}" style="display:inline-block;margin-top:12px;padding:4px 28px 8px;border-radius:22px;font-size:50px;white-space:nowrap;font-weight:800;${bad ? 'background:#FFB52E' : 'background:#2F3BD9;color:#fff'}">${a}</div></div>`).join('')}</div>
${end('last', `<div class="at big" style="top:360px;font-size:112px">Dua jawaban<br>kami masih<br>“belum”.</div><div class="at big" style="top:830px;font-size:84px;line-height:1.15">Aplikasi Anda<br>yang sekarang,<br>jawabannya apa?</div>`, 'Daftar: freejek.org/driver')}`,
    seek: `(t) => {
      pop('five', t, 0.45);
      wipe('list', t, 1.9);
      ${JSON.stringify(ASKED_AT)}.forEach((at, i) => { pop('q' + i, t, at); pop('a' + i, t, at + 0.9); });
      wipe('last', t, 13.6);
    }`,
  },
};

(async () => {
  const browser = await chromium.launch();
  for (const [name, { seconds, cover, sound, html, seek }] of Object.entries(reels).filter(([name]) => !only || name === only)) {
    const page = await browser.newPage({ viewport: { width: 1080, height: 1920 } });
    await page.setContent(`<style>${css}</style><body>${html}<script>${helpers}window.seek = ${seek};</script></body>`);
    const shot = async (t, options) => { await page.evaluate((t) => window.seek(t), t); return page.screenshot(options); };
    const out = `${__dirname}/reel-${name}`;
    if (moments) { for (const t of moments.split(',')) await shot(+t, { path: `${out}-${t}.jpg`, type: 'jpeg', quality: 90 }); continue; }
    await shot(cover, { path: `${out}.jpg`, type: 'jpeg', quality: 95 });
    const ffmpeg = spawn('ffmpeg', ['-y', '-loglevel', 'error', '-f', 'image2pipe', '-framerate', `${FPS}`, '-c:v', 'png', '-i', '-', '-f', 's16le', '-ar', `${RATE}`, '-ac', '1', '-i', 'pipe:3', '-vf', 'scale=out_color_matrix=bt709:out_range=tv,format=yuv420p', '-colorspace', 'bt709', '-color_primaries', 'bt709', '-color_trc', 'bt709', '-c:v', 'libx264', '-preset', 'slow', '-crf', '17', '-threads', '6', '-c:a', 'aac', '-b:a', '160k', '-ac', '2', '-movflags', '+faststart', `${out}.mp4`], { stdio: ['pipe', 'inherit', 'inherit', 'pipe'] });
    ffmpeg.stdio[3].end(soundtrack(seconds, sound));
    for (let i = 0; i < seconds * FPS; i++) if (!ffmpeg.stdin.write(await shot(i / FPS))) await once(ffmpeg.stdin, 'drain');
    ffmpeg.stdin.end();
    const [code] = await once(ffmpeg, 'close');
    assert.equal(code, 0, `${name}: ffmpeg failed`);
    console.log(`reel-${name}.mp4`, seconds, 'seconds');
    await page.close();
  }
  await browser.close();
})();

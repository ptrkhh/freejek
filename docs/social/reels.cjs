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

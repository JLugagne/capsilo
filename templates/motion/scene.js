import { onTheme, token } from 'oa-ui';

const { interpolate, spring, sequence, Easing, createPlayer } = window.OAMotion;
const TITLE = {{title_json}};
const FPS = 30;
const DURATION = 180;
const SCENE_2_START = 75;
const FONT = 'Geist, system-ui, sans-serif';

const canvas = document.getElementById('video');
const playBtn = document.getElementById('play');
const scrub = document.getElementById('scrub');
const timeEl = document.getElementById('time');
const pngBtn = document.getElementById('png');
const webmBtn = document.getElementById('webm');
const sceneBtns = Array.from(document.querySelectorAll('[data-scene]'));
const reduced = window.matchMedia('(prefers-reduced-motion: reduce)');
const portrait = window.matchMedia('(max-width: 640px)');

let pal = {};
let player = null;
let playing = false;
let exporting = false;
let currentFrame = 0;

function readPalette() {
  pal = {
    bg: token('bg'), surface: token('surface'), surface2: token('surface-2'), border: token('border-strong'),
    fg: token('fg'), muted: token('muted'), accent: token('accent'), accentStrong: token('accent-strong'),
    s1: token('series-1'), s2: token('series-2'), s3: token('series-3'),
  };
}

const probe = document.createElement('canvas').getContext('2d', { willReadFrequently: true });

function glow(c, pct) {
  probe.clearRect(0, 0, 1, 1);
  probe.fillStyle = c;
  probe.fillRect(0, 0, 1, 1);
  const [r, g, b] = probe.getImageData(0, 0, 1, 1).data;
  return 'rgba(' + r + ',' + g + ',' + b + ',' + pct / 100 + ')';
}

function fmt(frame) {
  const sec = frame / FPS;
  return String(Math.floor(sec / 60)).padStart(2, '0') + ':' + (sec % 60).toFixed(2).padStart(5, '0');
}

function wrap(ctx, text, maxW) {
  const lines = [];
  let line = '';
  for (const word of text.split(' ')) {
    const next = line ? line + ' ' + word : word;
    if (ctx.measureText(next).width > maxW && line) { lines.push(line); line = word; } else line = next;
  }
  if (line) lines.push(line);
  return lines;
}

function fit(ctx, text, weight, size, maxW) {
  let s = size;
  ctx.font = weight + ' ' + s + 'px ' + FONT;
  while (ctx.measureText(text).width > maxW && s > 20) { s -= 2; ctx.font = weight + ' ' + s + 'px ' + FONT; }
  return s;
}

function draw(ctx, frame, info) {
  const { width: W, height: H, fps } = info;
  const tall = H > W;
  const unit = tall ? W / 720 : W / 1280;

  const bg = ctx.createLinearGradient(0, 0, W, H);
  bg.addColorStop(0, pal.bg);
  bg.addColorStop(1, pal.surface2);
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, W, H);

  const orbX = W * 0.25 + Math.sin(frame / 28) * 70 * unit;
  const orbY = H * 0.3 + Math.cos(frame / 24) * 45 * unit;
  const rad = ctx.createRadialGradient(orbX, orbY, 10, orbX, orbY, 360 * unit);
  rad.addColorStop(0, glow(pal.accent, 22));
  rad.addColorStop(1, glow(pal.accent, 0));
  ctx.fillStyle = rad;
  ctx.fillRect(0, 0, W, H);

  const s1 = sequence(frame, 0, 85);
  if (s1.active) {
    const enter = spring({ frame: s1.localFrame, fps, config: { damping: 14, stiffness: 120 } });
    const exitOp = interpolate(s1.localFrame, [65, 84], [1, 0]);
    ctx.save();
    ctx.globalAlpha = Math.max(0, Math.min(1, enter * exitOp));
    ctx.translate(W / 2, H / 2 + (1 - enter) * 55);
    ctx.textAlign = 'center';
    ctx.fillStyle = pal.accentStrong;
    ctx.font = '700 ' + Math.round(26 * (tall ? 1.1 : 1)) + 'px ' + FONT;
    const eyebrow = tall ? ['PROGRAMMATIC MOTION'] : ['PROGRAMMATIC MOTION · STYLE REMOTION'];
    ctx.fillText(eyebrow[0], 0, tall ? -150 : -70);
    ctx.fillStyle = pal.fg;
    fit(ctx, TITLE, 800, tall ? 84 : 76, W * 0.86);
    ctx.fillText(TITLE, 0, tall ? -40 : 18);
    ctx.fillStyle = pal.muted;
    ctx.font = '500 ' + (tall ? 32 : 30) + 'px ' + FONT;
    const sub = wrap(ctx, '100% browser rendering. One-click WebM and PNG export.', W * 0.8);
    sub.forEach((l, i) => ctx.fillText(l, 0, (tall ? 40 : 78) + i * 44));
    ctx.restore();
  }

  const s2 = sequence(frame, SCENE_2_START, DURATION - SCENE_2_START);
  if (s2.active) {
    const cards = [
      { label: 'Isolation', value: 'Own origin', note: 'Every artefact runs apart from the app.', accent: pal.s1 },
      { label: 'Canvas and docs', value: '100% web', note: 'Plain HTML, CSS and JavaScript.', accent: pal.s2 },
      { label: 'Video export', value: 'WebM 30fps', note: 'Record the timeline in one click.', accent: pal.s3 },
    ];
    const titleOp = interpolate(s2.localFrame, [0, 18], [0, 1], { easing: Easing.easeOutCubic });
    ctx.save();
    ctx.globalAlpha = titleOp;
    ctx.fillStyle = pal.fg;
    ctx.textAlign = 'center';
    const heading = 'Ready for your animated demos';
    const hs = fit(ctx, heading, 800, tall ? 52 : 50, W * 0.9);
    ctx.fillText(heading, W / 2, tall ? H * 0.12 : H * 0.2);
    ctx.restore();

    const gap = 28 * unit;
    const cw = tall ? W - 80 : (W - 160 - gap * 2) / 3;
    const ch = tall ? (H * 0.78 - H * 0.2 - gap * 2) / 3 : H * 0.46;
    const top = tall ? H * 0.2 : H * 0.32;
    cards.forEach((c, idx) => {
      const sp = spring({ frame: Math.max(0, s2.localFrame - 10 - idx * 10), fps, config: { damping: 13, stiffness: 130 } });
      const x = tall ? 40 : 80 + idx * (cw + gap);
      const y = (tall ? top + idx * (ch + gap) : top) + (1 - sp) * 90;
      ctx.save();
      ctx.globalAlpha = Math.max(0, Math.min(1, sp));
      ctx.textAlign = 'left';
      ctx.fillStyle = pal.surface;
      ctx.strokeStyle = c.accent;
      ctx.lineWidth = 3;
      ctx.beginPath();
      ctx.roundRect(x, y, cw, ch, 24);
      ctx.fill();
      ctx.stroke();
      const pad = 32;
      ctx.fillStyle = pal.muted;
      ctx.font = '600 ' + (tall ? 28 : 26) + 'px ' + FONT;
      ctx.fillText(c.label, x + pad, y + (tall ? 52 : 64));
      ctx.fillStyle = c.accent;
      fit(ctx, c.value, 800, tall ? 52 : 46, cw - pad * 2);
      ctx.fillText(c.value, x + pad, y + (tall ? 112 : 140));
      ctx.fillStyle = pal.fg;
      ctx.font = '500 ' + (tall ? 26 : 24) + 'px ' + FONT;
      wrap(ctx, c.note, cw - pad * 2).forEach((l, i) => ctx.fillText(l, x + pad, y + (tall ? 156 : 200) + i * 34));
      ctx.restore();
    });

    const footOp = interpolate(s2.localFrame, [40, 60], [0, 1], { easing: Easing.easeOutCubic });
    ctx.save();
    ctx.globalAlpha = footOp;
    ctx.textAlign = 'center';
    ctx.fillStyle = pal.muted;
    ctx.font = '600 ' + (tall ? 28 : 26) + 'px ' + FONT;
    ctx.fillText('Edit scene.js to make it yours', W / 2, H - (tall ? 70 : 64));
    ctx.restore();
  }
}

function sync(frame) {
  currentFrame = frame;
  scrub.value = String(frame);
  timeEl.textContent = fmt(frame) + ' / ' + fmt(DURATION);
  sceneBtns.forEach((b) => {
    const start = Number(b.dataset.scene);
    const active = start === 0 ? frame < SCENE_2_START : frame >= SCENE_2_START;
    b.setAttribute('aria-pressed', String(active));
  });
}

function syncPlay() {
  playBtn.textContent = playing ? 'Pause' : 'Play';
  playBtn.setAttribute('aria-label', playing ? 'Pause' : 'Play');
  playBtn.setAttribute('aria-pressed', String(playing));
}

function mount() {
  if (player) player.destroy();
  const tall = portrait.matches;
  playing = !reduced.matches;
  player = createPlayer({
    canvas,
    title: TITLE,
    width: tall ? 720 : 1280,
    height: tall ? 1280 : 720,
    fps: FPS,
    durationInFrames: DURATION,
    autoPlay: playing,
    render: (ctx, frame, info) => { draw(ctx, frame, info); sync(frame); },
  });
  if (reduced.matches) player.seek(150);
  syncPlay();
}

function toggle() {
  player.toggle();
  playing = !playing;
  syncPlay();
}

playBtn.onclick = toggle;
scrub.oninput = () => {
  player.pause();
  playing = false;
  syncPlay();
  player.seek(Number(scrub.value));
};
sceneBtns.forEach((b) => {
  b.onclick = () => {
    player.pause();
    playing = false;
    syncPlay();
    player.seek(Number(b.dataset.scene) + (Number(b.dataset.scene) ? 50 : 30));
  };
});
pngBtn.onclick = () => player.exportPNG();
webmBtn.onclick = async () => {
  if (exporting) return;
  exporting = true;
  playing = false;
  syncPlay();
  webmBtn.disabled = true;
  webmBtn.textContent = 'Rendering WebM…';
  await player.exportWebM();
  exporting = false;
  webmBtn.disabled = false;
  webmBtn.textContent = 'Export WebM';
};
window.addEventListener('keydown', (e) => {
  const tag = e.target && e.target.tagName;
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'BUTTON') return;
  if (e.code === 'Space') { e.preventDefault(); toggle(); }
  else if (e.code === 'ArrowRight') { e.preventDefault(); player.pause(); playing = false; syncPlay(); player.seek(currentFrame + 1); }
  else if (e.code === 'ArrowLeft') { e.preventDefault(); player.pause(); playing = false; syncPlay(); player.seek(currentFrame - 1); }
});

portrait.addEventListener('change', mount);
readPalette();
mount();
onTheme(() => { readPalette(); if (player) player.seek(currentFrame); });

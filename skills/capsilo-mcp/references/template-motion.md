# Template: Programmatic Motion / Video (Remotion-Style)

Build animated product teasers, architecture explainers, data stories, and social clips (16:9, 9:16 Shorts/Reels, or 1:1) using built-in **`/_runtime/libs/motion.js`** (`window.OAMotion`) — 100% client-side with Play/Pause, timeline scrubbing, frame stepping (`←`/`→`), speed control, **PNG snapshot**, and **one-click `.webm` video export**!

## `window.OAMotion` API Reference

```html
<script src="/_runtime/libs/motion.js"></script>
```

- `OAMotion.interpolate(frame, inputRange, outputRange, { extrapolateLeft?, extrapolateRight?, easing? })` — maps frame numbers to animated values (clamped by default, just like Remotion).
- `OAMotion.spring({ frame, fps, from?, to?, config?: { damping, stiffness, mass } })` — physically-based spring motion.
- `OAMotion.sequence(frame, from, durationInFrames)` — returns `{ active, localFrame, progress }` for composing multi-scene timelines.
- `OAMotion.Easing` — `linear`, `easeInQuad`, `easeOutQuad`, `easeInOutQuad`, `easeOutCubic`, `easeInOutCubic`, `easeOutExpo`, `easeOutBack`.
- `OAMotion.createPlayer({ canvas, mountControls, title, width, height, fps, durationInFrames, autoPlay?, loop?, render(ctx, frame, info) })` — mounts the Remotion-style player bar with WebM & PNG export.

## Starter example (`index.html`, `style.css`, `scene.js`)

Keep the scene in `scene.js` (the artefact CSP blocks inline `<script>`), read colours from
the `oa-ui` tokens so the video matches the viewer's theme, and repaint in `onTheme()`.
Canvas cannot read CSS variables or `color-mix()`, so resolve tokens with `token()` first.

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width,initial-scale=1" />
  <title>Explainer video</title>
  <link rel="stylesheet" href="/_runtime/libs/oa-ui@1/oa-ui.css" />
  <link rel="stylesheet" href="/style.css" />
  <script src="/_runtime/libs/motion.js"></script>
</head>
<body>
  <main class="oa-page oa-page--narrow">
    <div class="stage oa-card oa-card--flush"><canvas id="video" aria-label="Animated explainer"></canvas></div>
    <div id="controls"></div>
  </main>
  <script type="module" src="/scene.js"></script>
</body>
</html>
```

```js
import { onTheme, token } from 'oa-ui';

const { interpolate, spring, sequence, Easing, createPlayer } = window.OAMotion;
let pal = {};
const player = createPlayer({
  canvas: document.getElementById('video'),
  mountControls: document.getElementById('controls'),
  title: 'release-teaser',
  width: 1280, height: 720, fps: 30, durationInFrames: 150,
  autoPlay: !matchMedia('(prefers-reduced-motion: reduce)').matches,
  render(ctx, frame, { width: W, height: H, fps }) {
    ctx.fillStyle = pal.bg;
    ctx.fillRect(0, 0, W, H);
    const s1 = sequence(frame, 0, 75);
    if (s1.active) {
      const sp = spring({ frame: s1.localFrame, fps, config: { damping: 14, stiffness: 120 } });
      ctx.globalAlpha = Math.min(1, sp * interpolate(s1.localFrame, [58, 74], [1, 0]));
      ctx.fillStyle = pal.fg;
      ctx.font = '700 72px Geist, system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText('Release 2.4', W / 2, H / 2 + (1 - sp) * 60);
      ctx.globalAlpha = 1;
    }
    const s2 = sequence(frame, 65, 85);
    if (s2.active) {
      const val = Math.round(interpolate(s2.localFrame, [0, 45], [0, 100], { easing: Easing.easeOutExpo }));
      ctx.fillStyle = pal.accent;
      ctx.font = '700 120px Geist, system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText(val + '%', W / 2, H / 2 + 30);
    }
  },
});
onTheme(() => { pal = { bg: token('bg'), fg: token('fg'), accent: token('accent') }; player.seek(0); });
```

The built-in `mountControls` bar is dark-styled; the motion template replaces it with its own
kit-styled controls (play/pause, scrub range, scene buttons, PNG and WebM export) driven by
`player.play()`, `pause()`, `toggle()` and `seek(frame)`.

Tip: on phones, recreate the player with a portrait canvas (`width: 720, height: 1280`) so text
stays readable; for Shorts/Reels use `1080 × 1920` and `.stage { aspect-ratio: 9/16; }`.

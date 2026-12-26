/**
 * OAMotion — Remotion-inspired client-side programmatic video & motion engine
 * for Capsilo (zero external dependencies, 100% compatible with opaque-origin sandbox).
 *
 * Usage:
 *   <script src="/_runtime/libs/motion.js"></script>
 *   const { interpolate, spring, sequence, Easing, createPlayer } = window.OAMotion;
 */
(function (global) {
  'use strict';

  const Easing = {
    linear: function (t) { return t; },
    easeInQuad: function (t) { return t * t; },
    easeOutQuad: function (t) { return t * (2 - t); },
    easeInOutQuad: function (t) { return t < 0.5 ? 2 * t * t : -1 + (4 - 2 * t) * t; },
    easeOutCubic: function (t) { const u = t - 1; return u * u * u + 1; },
    easeInOutCubic: function (t) { return t < 0.5 ? 4 * t * t * t : (t - 1) * (2 * t - 2) * (2 * t - 2) + 1; },
    easeOutExpo: function (t) { return t === 1 ? 1 : 1 - Math.pow(2, -10 * t); },
    easeOutBack: function (t) {
      const c1 = 1.70158;
      const c3 = c1 + 1;
      return 1 + c3 * Math.pow(t - 1, 3) + c1 * Math.pow(t - 1, 2);
    },
  };

  function interpolate(input, inputRange, outputRange, opts) {
    const options = opts || {};
    const left = options.extrapolateLeft || 'clamp';
    const right = options.extrapolateRight || 'clamp';
    const easing = typeof options.easing === 'function' ? options.easing : Easing.linear;
    const len = Math.min(inputRange.length, outputRange.length);
    if (len < 2) return outputRange[0] || 0;

    if (input <= inputRange[0]) {
      if (left === 'clamp') return outputRange[0];
      const t = (input - inputRange[0]) / (inputRange[1] - inputRange[0]);
      return outputRange[0] + t * (outputRange[1] - outputRange[0]);
    }
    if (input >= inputRange[len - 1]) {
      if (right === 'clamp') return outputRange[len - 1];
      const t = (input - inputRange[len - 2]) / (inputRange[len - 1] - inputRange[len - 2]);
      return outputRange[len - 2] + t * (outputRange[len - 1] - outputRange[len - 2]);
    }

    for (let i = 0; i < len - 1; i++) {
      const a = inputRange[i];
      const b = inputRange[i + 1];
      if (input >= a && input <= b) {
        const rawT = b === a ? 0 : (input - a) / (b - a);
        const t = easing(Math.max(0, Math.min(1, rawT)));
        return outputRange[i] + t * (outputRange[i + 1] - outputRange[i]);
      }
    }
    return outputRange[len - 1];
  }

  function spring(opts) {
    const o = opts || {};
    const frame = Math.max(0, Number(o.frame || 0));
    const fps = Number(o.fps || 30);
    const cfg = o.config || {};
    const mass = Number(cfg.mass || 1);
    const stiffness = Number(cfg.stiffness || 140);
    const damping = Number(cfg.damping || 16);
    const from = o.from !== undefined ? Number(o.from) : 0;
    const to = o.to !== undefined ? Number(o.to) : 1;

    if (frame <= 0) return from;
    const dt = 1 / (fps * 4);
    const steps = Math.min(4000, Math.round(frame * 4));
    let x = 0;
    let v = 0;
    for (let i = 0; i < steps; i++) {
      const a = (-stiffness * (x - 1) - damping * v) / mass;
      v += a * dt;
      x += v * dt;
    }
    return from + (to - from) * x;
  }

  function sequence(frame, from, durationInFrames) {
    const localFrame = frame - from;
    const active = localFrame >= 0 && localFrame < durationInFrames;
    const clamped = Math.max(0, Math.min(durationInFrames, localFrame));
    const progress = durationInFrames > 0 ? clamped / durationInFrames : 0;
    return { active: active, localFrame: localFrame, progress: progress };
  }

  function formatTime(frame, fps) {
    const sec = frame / fps;
    const mins = Math.floor(sec / 60);
    const rem = (sec - mins * 60).toFixed(2).padStart(5, '0');
    return String(mins).padStart(2, '0') + ':' + rem;
  }

  function createPlayer(opts) {
    const width = Number(opts.width || 1280);
    const height = Number(opts.height || 720);
    const fps = Number(opts.fps || 30);
    const durationInFrames = Math.max(1, Number(opts.durationInFrames || 150));
    const renderFn = opts.render;
    const title = opts.title || 'motion-video';
    const canvas = opts.canvas;
    if (!canvas || typeof renderFn !== 'function') {
      throw new Error('OAMotion.createPlayer requires canvas and render(ctx, frame, info)');
    }
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext('2d');

    let frame = 0;
    let playing = opts.autoPlay !== false;
    let loop = opts.loop !== false;
    let speed = 1;
    let recording = false;
    let lastTs = 0;
    let acc = 0;
    let rafId = 0;

    let ui = null;

    function drawFrame(f) {
      const clamped = Math.max(0, Math.min(durationInFrames - 1, Math.floor(f)));
      frame = clamped;
      ctx.save();
      ctx.clearRect(0, 0, width, height);
      renderFn(ctx, frame, {
        width: width,
        height: height,
        fps: fps,
        durationInFrames: durationInFrames,
        progress: durationInFrames > 1 ? frame / (durationInFrames - 1) : 1,
      });
      ctx.restore();
      if (ui) ui.sync();
    }

    function tick(ts) {
      rafId = requestAnimationFrame(tick);
      if (!playing) {
        lastTs = ts;
        return;
      }
      if (!lastTs) lastTs = ts;
      const elapsed = Math.min(0.1, (ts - lastTs) / 1000);
      lastTs = ts;
      acc += elapsed * fps * speed;
      if (acc >= 1) {
        const advance = Math.floor(acc);
        acc -= advance;
        let next = frame + advance;
        if (next >= durationInFrames) {
          if (loop && !recording) {
            next = 0;
          } else {
            next = durationInFrames - 1;
            playing = false;
          }
        }
        drawFrame(next);
      }
    }

    function play() {
      if (frame >= durationInFrames - 1) frame = 0;
      playing = true;
      lastTs = 0;
      if (ui) ui.sync();
    }

    function pause() {
      playing = false;
      if (ui) ui.sync();
    }

    function toggle() {
      if (playing) pause(); else play();
    }

    function seek(f) {
      acc = 0;
      drawFrame(f);
    }

    function exportPNG() {
      const a = document.createElement('a');
      a.download = title.replace(/[^a-z0-9_-]/gi, '_') + '-f' + frame + '.png';
      a.href = canvas.toDataURL('image/png');
      a.click();
    }

    function exportWebM() {
      if (recording) return Promise.resolve();
      if (typeof MediaRecorder === 'undefined' || !canvas.captureStream) {
        alert('MediaRecorder is not supported in this browser.');
        return Promise.resolve();
      }
      return new Promise(function (resolve) {
        recording = true;
        const prevLoop = loop;
        const prevSpeed = speed;
        loop = false;
        speed = 1;
        playing = false;
        acc = 0;
        if (ui) ui.sync();

        const mime = MediaRecorder.isTypeSupported('video/webm;codecs=vp9')
          ? 'video/webm;codecs=vp9'
          : 'video/webm';
        const stream = canvas.captureStream(fps);
        const rec = new MediaRecorder(stream, { mimeType: mime, videoBitsPerSecond: 6000000 });
        const chunks = [];
        rec.ondataavailable = function (e) { if (e.data && e.data.size > 0) chunks.push(e.data); };
        rec.onstop = function () {
          const blob = new Blob(chunks, { type: mime });
          const filename = title.replace(/[^a-z0-9_-]/gi, '_') + '.webm';
          const finish = function () {
            recording = false;
            loop = prevLoop;
            speed = prevSpeed;
            if (ui) ui.sync();
            resolve();
          };
          const oa = global.__artefact;
          if (oa && typeof oa.download === 'function') {
            let p;
            try { p = oa.download(blob, filename); } catch (_) { p = Promise.resolve(); }
            Promise.resolve(p).catch(function () {}).then(finish);
            return;
          }
          const url = URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = url;
          a.download = filename;
          a.click();
          setTimeout(function () { URL.revokeObjectURL(url); }, 3000);
          finish();
        };

        rec.start();
        let recFrame = 0;
        const interval = Math.round(1000 / fps);
        const timer = setInterval(function () {
          drawFrame(recFrame);
          recFrame++;
          if (recFrame >= durationInFrames) {
            clearInterval(timer);
            setTimeout(function () { rec.stop(); }, 120);
          }
        }, interval);
      });
    }

    if (opts.mountControls) {
      const host = opts.mountControls;
      host.innerHTML = '';
      const bar = document.createElement('div');
      bar.style.cssText =
        'display:flex;align-items:center;gap:10px;padding:10px 14px;background:#111116;border:1px solid #27272a;' +
        'border-radius:12px;color:#f4f4f5;font:12.5px/1.2 system-ui,-apple-system,sans-serif;flex-wrap:wrap;';

      const btnStyle =
        'background:#1e1e26;color:#f4f4f5;border:1px solid #32323d;border-radius:8px;padding:6px 11px;' +
        'cursor:pointer;font-weight:600;font-size:12px;';

      const playBtn = document.createElement('button');
      playBtn.type = 'button';
      playBtn.style.cssText = btnStyle + 'background:#6366f1;border-color:#6366f1;min-width:74px;';
      playBtn.onclick = toggle;

      const slider = document.createElement('input');
      slider.type = 'range';
      slider.min = '0';
      slider.max = String(durationInFrames - 1);
      slider.value = '0';
      slider.style.cssText = 'flex:1;min-width:140px;accent-color:#6366f1;cursor:pointer;';
      slider.oninput = function () {
        pause();
        seek(parseInt(slider.value, 10));
      };

      const tc = document.createElement('span');
      tc.style.cssText = 'font-family:ui-monospace,SFMono-Regular,monospace;color:#a1a1aa;font-size:11.5px;min-width:165px;text-align:right;';

      const speedBtn = document.createElement('button');
      speedBtn.type = 'button';
      speedBtn.style.cssText = btnStyle;
      speedBtn.onclick = function () {
        speed = speed === 1 ? 0.5 : speed === 0.5 ? 2 : 1;
        ui.sync();
      };

      const pngBtn = document.createElement('button');
      pngBtn.type = 'button';
      pngBtn.style.cssText = btnStyle;
      pngBtn.textContent = 'PNG';
      pngBtn.onclick = exportPNG;

      const webmBtn = document.createElement('button');
      webmBtn.type = 'button';
      webmBtn.style.cssText = btnStyle + 'background:#059669;border-color:#059669;';
      webmBtn.textContent = 'Export WebM';
      webmBtn.onclick = exportWebM;

      bar.append(playBtn, slider, tc, speedBtn, pngBtn, webmBtn);
      host.appendChild(bar);

      ui = {
        sync: function () {
          playBtn.textContent = playing ? 'Pause' : 'Play';
          slider.value = String(frame);
          tc.textContent = formatTime(frame, fps) + ' / ' + formatTime(durationInFrames, fps) + ' · f' + frame;
          speedBtn.textContent = speed + 'x';
          webmBtn.disabled = recording;
          webmBtn.textContent = recording ? 'Rendering WebM…' : 'Export WebM';
        },
      };

      window.addEventListener('keydown', function (e) {
        if (e.target && (e.target.tagName === 'INPUT' || e.target.tagName === 'TEXTAREA')) return;
        if (e.code === 'Space') { e.preventDefault(); toggle(); }
        else if (e.code === 'ArrowRight') { e.preventDefault(); pause(); seek(frame + 1); }
        else if (e.code === 'ArrowLeft') { e.preventDefault(); pause(); seek(frame - 1); }
      });
    }

    drawFrame(0);
    rafId = requestAnimationFrame(tick);

    return {
      play: play,
      pause: pause,
      toggle: toggle,
      seek: seek,
      exportPNG: exportPNG,
      exportWebM: exportWebM,
      destroy: function () { cancelAnimationFrame(rafId); },
    };
  }

  global.OAMotion = Object.freeze({
    Easing: Easing,
    interpolate: interpolate,
    spring: spring,
    sequence: sequence,
    createPlayer: createPlayer,
  });
})(window);

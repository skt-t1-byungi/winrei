const $ = (selector) => document.querySelector(selector);
const reduced = matchMedia("(prefers-reduced-motion: reduce)");

// Keep the public URL for static copies. Resolve the guide on the current site.
const setupPrompt = $("#prompt");
const guide = $("#agent-guide");
if (guide.protocol === "https:" || guide.protocol === "http:") {
  const [request] = setupPrompt.value.split("\n");
  setupPrompt.value = request + "\n" + guide.href;
}

const copy = $(".agent-setup button");
copy.hidden = false;
copy.addEventListener("click", async () => {
  const status = $(".agent-setup output");
  try {
    await navigator.clipboard.writeText(setupPrompt.value);
    status.value = copy.dataset.done;
  } catch {
    setupPrompt.focus({preventScroll: true});
    setupPrompt.select();
    status.value = copy.dataset.manual;
  }
  status.scrollIntoView({block: "nearest"});
});

// The shortcut to setup comes into the bar when the buttons of the first scene have left.
new IntersectionObserver(([{ isIntersecting, boundingClientRect }]) => {
  document.body.classList.toggle("past", !isIntersecting && boundingClientRect.top < 200);
}, { rootMargin: "-56px 0px 0px" }).observe($(".lead .buttons"));

// The bar gets lower as soon as the page moves, in its own time, and tall again at the very top.
const bar = $(".bar");
const settle = () => bar.classList.toggle("dense", scrollY > (bar.classList.contains("dense") ? 2 : 12));
addEventListener("scroll", settle, { passive: true });
settle();

function startMotion() {
  // A part opens when its characters come up.
  const opening = new IntersectionObserver((entries) => {
    for (const { target, isIntersecting, boundingClientRect } of entries) {
      if (!isIntersecting && boundingClientRect.top > 0) continue;
      opening.unobserve(target);
      target.closest(".part").classList.add("in");
    }
  }, { rootMargin: "0px 0px -16% 0px" });
  document.querySelectorAll(".glyph").forEach((glyph) => opening.observe(glyph));

  // First scene: the code goes over, the app answers, and what the sight has seen is put together on the Mac.
  const stage = $(".stage"), again = $(".again"), ground = lattice($(".scene"));
  // The recorder counts on, except in the picture on the Mac, which shows the moment when the sight closed.
  const clocks = document.querySelectorAll(":is(.desktop, .view) .time");
  const animations = () => stage.getAnimations({ subtree: true }).filter((part) => part.effect.getTiming().iterations === 1);
  let seconds, ticking, score;
  const tick = () => {
    if (document.hidden || still()) return;
    seconds++;
    for (const clock of clocks) clock.textContent = new Date(seconds * 1000).toISOString().slice(14, 19);
  };
  const run = () => {
    clearInterval(ticking);
    seconds = 42;
    tick();
    seconds = 42;
    ticking = setInterval(tick, 1000);
    ground($(".pc .frame"), 560);
    assemble($(".shot"), 1950, 520, 1);
    // Changing the system motion preference can cancel CSS animations.
    Promise.allSettled(score.map((part) => part.finished)).then(() => (again.hidden = false));
  };
  scene(stage, $(".screen.pc"), 0.6, 900, () => {
    // WebKit may not have built the animation list when the stylesheet first applies.
    score = animations();
    run();
  });
  again.addEventListener("click", () => {
    again.hidden = true;
    for (const part of score) { part.cancel(); part.play(); }
    run();
  });

  // Whoever wants to read in peace can stop what goes on by itself.
  const hold = $(".hold");
  hold.hidden = false;
  hold.addEventListener("click", () => {
    hold.setAttribute("aria-pressed", document.documentElement.classList.toggle("still"));
    dispatchEvent(new Event("still"));
  });

  // Connect: the number is read digit by digit.
  scene($(".handover"), $(".client .boxes"), 1, 150, decode);

  // Check: the window is put together again, whole.
  const night = lattice($(".check"));
  scene($(".fix"), $(".fix .view"), 0.7, 100, () => {
    assemble($(".view:not(.bad) .frame"), 1120, 480, -1);
    night($(".view:not(.bad) .frame"), 1660);
  });

  lattice($(".sync"));
  waves($(".flow"));

  // Trust: the two halves close, and lock.
  const floor = lattice($(".trust")), joint = $(".joint");
  meet(joint, 0.7, () => setTimeout(() => { joint.classList.add("locked"); floor(joint, 330); }, 620));

  // The dark part opens to its full width, the window of the Mac app comes in, and the last character rises.
  meet($(".check"), 0.12);
  meet($(".crop"), 0.35);
  meet($("footer"), 0.4);

  // The static page stays visible until the scenes have their observers.
  document.documentElement.classList.add("js");
  reduced.addEventListener("change", () => {
    if (reduced.matches || !stage.classList.contains("play")) return;
    requestAnimationFrame(() => {
      if (reduced.matches) return;
      score = animations();
      again.hidden = false;
    });
  });
}

function still() {
  return reduced.matches || document.documentElement.classList.contains("still");
}

// Plays a scene once, when enough of what it is about can be seen, after a rest.
function scene(el, subject, share, rest, begin) {
  let since;
  const watch = new IntersectionObserver((entries) => {
    const { intersectionRatio, intersectionRect, rootBounds, time } = entries.at(-1);
    since ??= time; // the first frame of the page
    if (intersectionRatio < share && intersectionRect.height < rootBounds.height * 0.6) return;
    watch.disconnect();
    const play = () => { begin(); el.classList.add("play"); };
    setTimeout(() => {
      if (reduced.matches) reduced.addEventListener("change", play, { once: true });
      else play();
    }, Math.max(100, rest - (time - since)));
  }, { rootMargin: "-56px 0px -10% 0px", threshold: [0.1, 0.2, 0.3, 0.4, share] });
  watch.observe(subject);
}

// Nothing is tied to the scrolling, which would make it stutter: what comes into view moves once, in its own time.
function meet(el, share, begin) {
  const watch = new IntersectionObserver((entries) => {
    const { intersectionRatio, intersectionRect } = entries.at(-1);
    if (intersectionRatio < share && intersectionRect.height < innerHeight * 0.5) return;
    watch.disconnect();
    el.classList.add("shown");
    begin?.();
  }, { rootMargin: "-56px 0px -8% 0px", threshold: [share / 2, share, 0.5, 0.75] });
  watch.observe(el);
}

function box(what) {
  const { left, top, width, height } = what.getBoundingClientRect();
  return { x: left + width / 2, y: top + height / 2, width, height };
}

// Reads the six digits on the PC one after the other. The boxes on the Mac search until theirs has been read.
function decode() {
  const layer = $(".pairing"), number = $(".digits"), slots = [...layer.querySelectorAll(".boxes i")], digits = slots.map((slot) => slot.textContent);
  const { left, top } = layer.getBoundingClientRect(), range = document.createRange(), sight = document.createElement("i");
  const places = [0, 1, 2, 4, 5, 6].map((at) => {
    range.setStart(number.firstChild, at); range.setEnd(number.firstChild, at + 1);
    return box(range);
  });
  const height = parseFloat(getComputedStyle(number).fontSize) * 0.98;
  sight.className = "lock read";
  layer.append(sight);
  slots.forEach((slot) => slot.classList.add("open"));
  const first = 360, each = 140;
  let start, shown = -1;
  const step = (now) => {
    start ??= now;
    const read = reduced.matches ? 7 : Math.floor((now - start - first) / each); // the digit that is being read
    slots.forEach((slot, i) => {
      slot.firstChild.textContent = i < read ? digits[i] : (Math.floor((now - start) / 70) * 7 + i * 3) % 10;
      slot.classList.toggle("open", i >= read);
      slot.classList.toggle("hit", i === read - 1);
    });
    if (read >= 0 && read < 6 && read !== shown) {
      const { x, y, width } = places[(shown = read)];
      Object.assign(sight.style, { visibility: "visible", left: `${x - width / 2 - 3}px`, top: `${y - height / 2}px`, width: `${width + 6}px`, height: `${height}px`, translate: `${-left}px ${-top}px` });
    }
    if (read < 7) return requestAnimationFrame(step);
    sight.remove();
  };
  requestAnimationFrame(step);
}

// Puts a window together from hexagonal pieces, beginning at the side the signal comes from: 1 is the right side and -1 the left.
function assemble(el, delay, time, side) {
  const canvas = document.createElement("canvas"), pen = canvas.getContext("2d"), dense = Math.min(2, devicePixelRatio);
  const width = el.clientWidth, height = el.clientHeight, r = Math.max(13, width / 15), w = r * Math.sqrt(3), cells = [];
  canvas.className = "cells";
  canvas.width = (width + 2) * dense; canvas.height = (height + 2) * dense;
  pen.scale(dense, dense);
  for (let row = 0, y = 0; y < height + r; row++, y += r * 1.5) for (let x = row % 2 ? 0 : w / 2; x < width + w; x += w) {
    const way = side > 0 ? 1 - x / width : x / width;
    cells.push({ x, y, at: 0.62 * way + 0.2 * ((x * 13.7 + y * 7.3) % 1) , red: (row * 5 + Math.round(x / w) * 3) % 11 === 0 });
  }
  const step = (now) => {
    if (reduced.matches) return canvas.remove();
    const p = (now - start) / time;
    pen.clearRect(0, 0, width + 2, height + 2);
    for (const { x, y, at, red } of cells) {
      const done = Math.min(1, Math.max(0, (p - at) / 0.18));
      if (done === 1) continue;
      pen.beginPath();
      for (let k = 0; k < 6; k++) pen.lineTo(x + r * Math.sin((k * Math.PI) / 3), y + r * Math.cos((k * Math.PI) / 3));
      pen.closePath();
      if (done < 0.5) { pen.fillStyle = "#1b1f24"; pen.fill(); pen.strokeStyle = "#1b1f24"; pen.lineWidth = 1; pen.stroke(); }
      if (done > 0) { pen.strokeStyle = red ? "#c8323c" : done < 0.5 ? "#bacad8" : "#7f9ab3"; pen.lineWidth = red ? 2 : 1; pen.stroke(); }
    }
    if (p < 1) requestAnimationFrame(step);
    else canvas.remove();
  };
  const start = performance.now() + delay;
  el.append(canvas);
  requestAnimationFrame(step);
}

// Two waves out of step become one on the way from the Mac to the PC. Then the changed files go over on it.
function waves(flow) {
  const [far, near, ...signals] = flow.querySelectorAll("path");
  let sync = 0, phase = 0, begun = 0, met = 0, last = 0, frame = 0, seen = false;
  const height = (x, pc) => {
    const t = Math.min(1, Math.max(0, (x + sync - 1) / 0.72)), s = t * t * (3 - 2 * t);
    return 80 - (44 + (1 - s) * (pc ? 12 : -4)) * (1 - 0.42 * s) * Math.sin(2 * Math.PI * (x * 5 - phase) + (pc ? (1 - s) * 2.5 : 0));
  };
  const step = (now) => {
    if (reduced.matches) { frame = 0; return; }
    if (!still()) phase += (0.45 * Math.min(50, now - last)) / 1000;
    last = now;
    if (begun && sync < 1) {
      const p = Math.min(1, (now - begun) / 1200);
      sync = 1 - (1 - p) ** 3;
      if (p > 0.5) met ||= now;
    }
    for (const [path, pc] of [[far, true], [near, false]]) {
      let d = "M";
      for (let n = 0; n <= 120; n++) d += `${n * 5} ${height(n / 120, pc).toFixed(1)} `;
      path.setAttribute("d", d);
    }
    signals.forEach((signal, i) => {
      const p = met ? (now - met - 150 - i * 420) / 900 : 0, head = Math.min(100, 112 * p), tail = Math.max(0, 112 * p - 12);
      signal.setAttribute("d", near.getAttribute("d"));
      signal.style.strokeDasharray = p > 0 && p < 1 ? `0 ${tail} ${Math.max(0, head - tail)} 200` : "";
      if (p >= 1) flow.classList.add("got" + i);
    });
    frame = seen && !(still() && flow.classList.contains("got1")) ? requestAnimationFrame(step) : 0;
  };
  const wake = () => { if (!frame && seen) { last = performance.now(); frame = requestAnimationFrame(step); } };
  new IntersectionObserver(([{ isIntersecting }]) => { seen = isIntersecting; wake(); }).observe(flow);
  addEventListener("still", wake);
  reduced.addEventListener("change", wake);
  meet(flow, 0.6, () => { begun = performance.now(); wake(); });
}

// The hexagon field of the apps lies behind some parts, mostly in the dark. The pointer lights it, and so does whatever has arrived.
// The light is one drop of three bodies on springs: it stretches when the pointer hurries, and its tail snaps back and makes it swell.
const hand = { x: 0, y: 0, on: false, frame: 0, last: 0, over: new Set() };
const drop = [[210, 19, 215], [105, 12, 185], [58, 8.5, 150]].map(([pull, drag, size]) => ({ x: 0, y: 0, vx: 0, vy: 0, pull, drag, size }));
// One step of a spring; the answer says whether it still moves.
function spring(body, x, y, pull, drag, passed) {
  for (let left = passed / 1000; left > 0; left -= 0.008) {
    const dt = Math.min(0.008, left);
    body.vx += ((x - body.x) * pull - body.vx * drag) * dt; body.vy += ((y - body.y) * pull - body.vy * drag) * dt;
    body.x += body.vx * dt; body.y += body.vy * dt;
  }
  return Math.abs(x - body.x) + Math.abs(y - body.y) > 0.4 || Math.abs(body.vx) + Math.abs(body.vy) > 4;
}
function warm(now) {
  const passed = Math.max(1, Math.min(40, now - hand.last));
  hand.last = now;
  let going = false, ahead = { x: hand.x, y: hand.y + scrollY };
  // After a jump it starts again at the pointer.
  if (Math.abs(drop[0].y - ahead.y) > 1400) gather();
  for (const body of drop) { going = spring(body, ahead.x, ahead.y, body.pull, body.drag, passed) || going; ahead = body; }
  for (const draw of hand.over) going = draw(now, passed) || going;
  hand.frame = going ? requestAnimationFrame(warm) : 0;
}
function gather() {
  for (const body of drop) Object.assign(body, { x: hand.x, y: hand.y + scrollY, vx: 0, vy: 0 });
}
function wake() {
  if (reduced.matches || hand.frame) return;
  hand.last = performance.now();
  hand.frame = requestAnimationFrame(warm);
}
if (matchMedia("(hover: hover)").matches) {
  addEventListener("pointermove", ({ clientX, clientY }) => {
    hand.x = clientX; hand.y = clientY;
    if (!hand.on) gather();
    hand.on = true;
    wake();
  }, { passive: true });
  document.documentElement.addEventListener("pointerleave", () => { hand.on = false; wake(); });
  // It lies on the page, so that it goes along when the page scrolls, and is then pulled back to the pointer.
  addEventListener("scroll", () => hand.on && wake(), { passive: true });
}

// The same chance for the same place, every time; and chances that flow into each other like clouds
const chance = (x, y) => { const n = Math.sin(x * 127.1 + y * 311.7) * 43758.5453; return n - Math.floor(n); };
const soft = (t) => { t = Math.max(0, Math.min(1, t)); return t * t * (3 - 2 * t); };
const cloud = (x, y) => {
  const i = Math.floor(x), j = Math.floor(y), u = soft(x - i), v = soft(y - j);
  return (chance(i, j) * (1 - u) + chance(i + 1, j) * u) * (1 - v) + (chance(i, j + 1) * (1 - u) + chance(i + 1, j + 1) * u) * v;
};

// A piece of the field, 17 by 9 of the cells of --hex in style.css. Its lines are not all equally strong, and a few cells hold a mark.
function hexagons(color, dense) {
  const piece = document.createElement("canvas"), pen = piece.getContext("2d"), across = 17, down = 9;
  piece.width = across * 42 * dense; piece.height = down * 72 * dense;
  pen.scale(3 * dense, 3 * dense);
  pen.strokeStyle = pen.fillStyle = color;
  const cell = (x, y, r) => { pen.beginPath(); for (const [a, b] of [[0, -8], [7, -4], [7, 4], [0, 8], [-7, 4], [-7, -4]]) pen.lineTo(x + a * r, y + b * r); pen.closePath(); };
  for (let row = 0; row < down; row++) for (let col = 0; col < across; col++) for (const [x, y] of [[col * 14, row * 24], [(col - across) * 14, row * 24], [col * 14, (row - down) * 24], [(col - across) * 14, (row - down) * 24]]) {
    pen.lineWidth = 0.36;
    [[7, 0, 14, 4], [14, 4, 14, 12], [14, 12, 7, 16], [7, 16, 0, 12], [0, 4, 7, 0], [7, 16, 7, 24]].forEach(([x1, y1, x2, y2], n) => {
      pen.globalAlpha = 0.5 + 0.5 * chance(col * 6 + n, row + 40);
      pen.beginPath(); pen.moveTo(x + x1, y + y1); pen.lineTo(x + x2, y + y2); pen.stroke();
    });
    [[x + 7, y + 8], [x + 14, y + 20]].forEach(([cx, cy], n) => {
      const mark = chance(col + n * 31, row + 7);
      if (mark < 0.13) { pen.globalAlpha = 0.09 + mark; cell(cx, cy, 0.94); pen.fill(); }
      else if (mark < 0.18) { pen.globalAlpha = 0.55; pen.lineWidth = 0.3; cell(cx, cy, 0.62); pen.stroke(); }
      else if (mark < 0.22) { pen.globalAlpha = 0.8; pen.beginPath(); pen.arc(cx, cy, 0.55, 0, 7); pen.fill(); }
    });
  }
  return piece;
}

function lattice(part) {
  const canvas = part.appendChild(document.createElement("canvas")), pen = canvas.getContext("2d"), dark = part.matches(".check"), arrivals = new Set();
  const map = document.createElement("canvas"), plot = map.getContext("2d"), grain = 24;
  const swell = { x: 0, y: 0, vx: 0, vy: 0 };
  let width = 0, height = 0, cols = 0, rows = 0, field, picture, heat, gain, bend, linger, lit = null;
  canvas.className = "lattice";
  canvas.setAttribute("aria-hidden", "true");
  const measure = () => {
    const dense = Math.min(2, Math.ceil(devicePixelRatio)), { left, top } = part.getBoundingClientRect(), range = document.createRange();
    width = part.clientWidth; height = part.clientHeight;
    canvas.width = width * dense; canvas.height = height * dense;
    pen.setTransform(dense, 0, 0, dense, 0, 0);
    const [atX, atY] = getComputedStyle(part, "::before").backgroundPosition.split(" ").map(parseFloat);
    field = pen.createPattern(hexagons(dark ? "#a9c0d3" : "#5d83a5", dense), "repeat");
    field.setTransform(new DOMMatrix().translate(atX, atY).scale(1 / dense));
    const words = [...part.querySelectorAll("h2, h3, p, dt, dd, figcaption")].map((text) => { range.selectNodeContents(text); return range.getBoundingClientRect(); });
    cols = map.width = Math.ceil(width / grain); rows = map.height = Math.ceil(height / grain);
    picture = plot.createImageData(cols, rows);
    [heat, gain, bend, linger] = Array.from({ length: 4 }, () => new Float32Array(cols * rows));
    for (let k = 0; k < heat.length; k++) {
      const x = ((k % cols) + 0.5) * grain, y = (Math.floor(k / cols) + 0.5) * grain;
      // It stays away from the next part and from the words.
      let free = 1;
      for (const word of words) free = Math.min(free, 0.15 + 0.85 * soft((Math.hypot(Math.max(word.left - left - x, 0, x - word.right + left), Math.max(word.top - top - y, 0, y - word.bottom + top)) - 6) / 50));
      gain[k] = free * soft((Math.min(y, height - y) - 14) / 130) * (0.42 + 0.58 * cloud(x / 95, y / 95));
      bend[k] = 0.72 + 0.56 * cloud(x / 170 + 9, y / 170);
      linger[k] = 110 + 900 * cloud(x / 120 + 3, y / 120 + 7) ** 3;
      picture.data.set(dark ? [127, 154, 179, 0] : [255, 255, 255, 0], k * 4);
    }
    lit = null;
    wake();
  };
  new ResizeObserver(measure).observe(part);
  document.fonts.ready.then(measure);
  const draw = (now, passed) => {
    if (!heat) return false;
    const { left, top } = part.getBoundingClientRect(), fronts = [];
    const here = hand.on && hand.x >= left && hand.x < left + width && hand.y >= top && hand.y < top + height;
    // The light of a part swells up when the pointer comes in, and shrinks when it goes.
    let going = spring(swell, here ? 1000 : 0, 0, 120, 13, passed) || arrivals.size > 0;
    const size = Math.max(0, swell.x / 1000), bodies = drop.map((body) => ({ x: body.x - left, y: body.y - scrollY - top, force: (body.size * size) ** 2 }));
    for (const arrival of arrivals) {
      const p = (now - arrival.start) / 1300;
      if (p >= 1) arrivals.delete(arrival);
      else fronts.push({ ...arrival, front: arrival.reach * (1 - (1 - p) ** 2.4), power: 0.9 * (1 - p) });
    }
    let x0 = cols, x1 = -1, y0 = rows, y1 = -1;
    for (let row = 0, k = 0; row < rows; row++) for (let col = 0; col < cols; col++, k++) {
      const x = (col + 0.5) * grain, y = (row + 0.5) * grain;
      let goal = 0, wait = 40;
      if (size > 0.02) {
        let force = 0;
        for (const body of bodies) force += body.force / (((x - body.x) ** 2 + (y - body.y) ** 2) * bend[k] + 900);
        goal = soft((force - 0.42) / 1.25);
      }
      for (const { x: ax, y: ay, front, power } of fronts) {
        const behind = front - Math.sqrt((x - ax) ** 2 + (y - ay) ** 2) * bend[k];
        if (behind > 0 && behind < 360 && power * (1 - behind / 360) > goal) { goal = power * (1 - behind / 360); wait = 110; }
      }
      goal *= gain[k];
      const gap = goal - heat[k];
      if (Math.abs(gap) > 0.004) { heat[k] += (gap * passed) / (passed + (gap > 0 ? wait : linger[k])); going = true; } else heat[k] = goal;
      picture.data[k * 4 + 3] = heat[k] * 255;
      if (heat[k] > 0.012) { x0 = Math.min(x0, col); x1 = Math.max(x1, col); y0 = Math.min(y0, row); y1 = Math.max(y1, row); }
    }
    // Only the box that is warm is drawn, which keeps large screens smooth.
    if (lit) pen.clearRect(...lit);
    lit = null;
    if (x1 < 0) return going;
    lit = [(x0 - 1) * grain, (y0 - 1) * grain, (x1 - x0 + 3) * grain, (y1 - y0 + 3) * grain];
    plot.putImageData(picture, 0, 0);
    pen.save();
    pen.beginPath(); pen.rect(...lit); pen.clip();
    pen.drawImage(map, 0, 0, cols * grain, rows * grain);
    pen.globalCompositeOperation = "source-in";
    pen.globalAlpha = dark ? 0.72 : 0.92;
    pen.fillStyle = field;
    pen.fillRect(...lit);
    pen.globalCompositeOperation = "destination-over";
    pen.globalAlpha = dark ? 0.12 : 0.7;
    pen.drawImage(map, 0, 0, cols * grain, rows * grain);
    pen.restore();
    return going;
  };
  new IntersectionObserver((entries) => { hand.over[entries.at(-1).isIntersecting ? "add" : "delete"](draw); wake(); }).observe(part);
  return (target, delay) => setTimeout(() => {
    const at = box(target), { left, top } = part.getBoundingClientRect();
    arrivals.add({ x: at.x - left, y: at.y - top, reach: Math.min(1100, width * 0.8), start: performance.now() });
    wake();
  }, delay);
}

if (reduced.matches) reduced.addEventListener("change", startMotion, { once: true });
else startMotion();

const $ = (selector) => document.querySelector(selector);
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;

// The download comes into the bar when the buttons of the first scene have left.
new IntersectionObserver(([{ isIntersecting, boundingClientRect }]) => {
  document.body.classList.toggle("past", !isIntersecting && boundingClientRect.top < 200);
}, { rootMargin: "-80px 0px 0px" }).observe($(".lead .buttons"));

if (!calm) {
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
  const score = stage.getAnimations({ subtree: true }).filter((part) => part.effect.getTiming().iterations === 1);
  // The recorder counts on, except in the picture on the Mac, which shows the moment when the sight closed.
  const clocks = document.querySelectorAll(":is(.desktop, .view) .time");
  let seconds, ticking;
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
    Promise.all(score.map((part) => part.finished)).then(() => (again.hidden = false));
  };
  scene(stage, $(".screen.pc"), 0.6, 900, run);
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

  // Trust: the reader brings the two halves together, and they lock.
  const floor = lattice($(".trust"));
  follow($(".joint"), (done, joint) => {
    joint.style.setProperty("--gap", 1 - done);
    if (done < 0.97 || joint.classList.contains("locked")) return;
    joint.classList.add("locked");
    floor(joint, 330);
  }, 0.86);
}

function still() {
  return document.documentElement.classList.contains("still");
}

// Plays a scene once, when enough of what it is about can be seen, after a rest.
function scene(el, subject, share, rest, begin) {
  let since;
  const watch = new IntersectionObserver((entries) => {
    const { intersectionRatio, intersectionRect, rootBounds, time } = entries.at(-1);
    since ??= time; // the first frame of the page
    if (intersectionRatio < share && intersectionRect.height < rootBounds.height * 0.6) return;
    watch.disconnect();
    setTimeout(() => { begin(); el.classList.add("play"); }, Math.max(100, rest - (time - since)));
  }, { rootMargin: "-80px 0px -10% 0px", threshold: [0.1, 0.2, 0.3, 0.4, share] });
  watch.observe(subject);
}

// Ties a drawing to the scrolling: 0 as it comes up from the bottom edge, 1 once all of it is well in view. It never goes back.
// From `snap` on it closes by itself.
function follow(el, draw, snap = 1) {
  let done = 0, last = 0, frame = 0;
  const step = (now) => {
    const { top, height } = el.getBoundingClientRect(), passed = now - last;
    const to = done >= snap ? 1 : Math.min(1, Math.max(done, (innerHeight - top - height * 0.35) / (height * 0.65 + innerHeight * 0.03)));
    done += (to - done) * (1 - Math.exp(-passed / 80));
    if (1 - done < 0.004) done = 1;
    last = now;
    draw(done, el);
    if (done === 1) watch.disconnect();
    else frame = requestAnimationFrame(step);
  };
  const watch = new IntersectionObserver(([{ isIntersecting }]) => {
    cancelAnimationFrame(frame);
    if (isIntersecting) { last = performance.now(); frame = requestAnimationFrame(step); }
  });
  draw(0, el);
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
    const read = Math.floor((now - start - first) / each); // the digit that is being read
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
  let sync = 0, phase = 0, met = 0, last = 0, frame = 0, seen = false;
  const height = (x, pc) => {
    const t = Math.min(1, Math.max(0, (x + sync - 1) / 0.72)), s = t * t * (3 - 2 * t);
    return 80 - (44 + (1 - s) * (pc ? 12 : -4)) * (1 - 0.42 * s) * Math.sin(2 * Math.PI * (x * 5 - phase) + (pc ? (1 - s) * 2.5 : 0));
  };
  const step = (now) => {
    if (!still()) phase += (0.45 * Math.min(50, now - last)) / 1000;
    last = now;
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
  follow(flow, (done) => { sync = done; if (done === 1) met ||= performance.now(); });
}

// The hexagon field of the apps lies behind a part, mostly in the dark. Light shows it: around the pointer, and once from where something has arrived.
const lamp = { x: 0, y: 0, toX: 0, toY: 0, on: false, power: 0, frame: 0, last: 0, over: new Set() };
function light(now = performance.now()) {
  const passed = Math.min(50, now - lamp.last), lag = 1 - Math.exp(-passed / 110);
  lamp.last = now;
  lamp.x += (lamp.toX - lamp.x) * lag; lamp.y += (lamp.toY - lamp.y) * lag;
  lamp.power += (lamp.on - lamp.power) * (1 - Math.exp(-passed / 260));
  let going = Math.abs(lamp.on - lamp.power) > 0.004 || Math.hypot(lamp.toX - lamp.x, lamp.toY - lamp.y) > 0.3;
  for (const draw of lamp.over) going = draw(now) || going;
  lamp.frame = going ? requestAnimationFrame(light) : 0;
}
function wake() {
  if (lamp.frame) return;
  lamp.last = performance.now();
  lamp.frame = requestAnimationFrame(light);
}
if (!calm && matchMedia("(hover: hover)").matches) {
  addEventListener("pointermove", ({ clientX, clientY }) => {
    lamp.toX = clientX; lamp.toY = clientY;
    if (lamp.power < 0.02) { lamp.x = clientX; lamp.y = clientY; }
    lamp.on = true;
    wake();
  }, { passive: true });
  document.documentElement.addEventListener("pointerleave", () => { lamp.on = false; wake(); });
  addEventListener("scroll", () => lamp.on && wake(), { passive: true });
}
function lattice(part) {
  const canvas = part.appendChild(document.createElement("canvas")), pen = canvas.getContext("2d"), dark = part.matches(".check"), arrivals = new Set();
  const words = document.createElement("canvas"), ink = words.getContext("2d"), grain = 16;
  let width = 0, height = 0, field, lit = null;
  canvas.className = "lattice";
  canvas.setAttribute("aria-hidden", "true");
  const measure = () => {
    const dense = Math.min(2, devicePixelRatio), { left, top } = part.getBoundingClientRect(), range = document.createRange();
    width = part.clientWidth; height = part.clientHeight;
    canvas.width = width * dense; canvas.height = height * dense;
    pen.setTransform(dense, 0, 0, dense, 0, 0);
    // The same cell as --hex in style.css, counted from the right edge
    const cell = document.createElement("canvas"), nib = cell.getContext("2d");
    cell.width = Math.round(42 * dense); cell.height = Math.round(72 * dense);
    nib.scale(cell.width / 14, cell.height / 24);
    nib.lineWidth = 0.36; nib.strokeStyle = dark ? "#a9c0d3" : "#5d83a5";
    nib.stroke(new Path2D("M7 0L14 4V12L7 16L0 12V4ZM7 16V24"));
    field = pen.createPattern(cell, "repeat");
    field.setTransform(new DOMMatrix().translate(width % 42, 0).scale(42 / cell.width, 72 / cell.height));
    // Where the words are, in a tiny picture that becomes soft when it is drawn large
    words.width = Math.ceil(width / grain); words.height = Math.ceil(height / grain);
    for (const text of part.querySelectorAll("h2, h3, p, dt, dd, figcaption")) {
      range.selectNodeContents(text);
      const { x, y, width: w, height: h } = range.getBoundingClientRect();
      ink.fillRect((x - left) / grain, (y - top) / grain, w / grain, h / grain);
    }
    lit = null;
    wake();
  };
  new ResizeObserver(measure).observe(part);
  document.fonts.ready.then(measure);
  const shine = ({ x, y, reach, power }, color, most) => {
    const shade = pen.createRadialGradient(x, y, 0, x, y, reach);
    for (let q = 0; q <= 1; q += 0.125) shade.addColorStop(q, `rgba(${color}, ${most * power * (1 - q * q) ** 2})`);
    pen.fillStyle = shade;
    pen.fillRect(...lit);
  };
  const draw = (now) => {
    const { left, top } = part.getBoundingClientRect(), lights = [];
    if (lamp.power > 0.004) lights.push({ x: lamp.x - left, y: lamp.y - top, reach: 420, power: lamp.power });
    for (const arrival of arrivals) {
      const p = (now - arrival.start) / 2000;
      if (p >= 1) arrivals.delete(arrival);
      else lights.push({ ...arrival, reach: 120 + arrival.reach * (1 - (1 - p) ** 3), power: Math.min(1, p * 8) * (1 - p) ** 1.4 });
    }
    const near = lights.filter(({ x, y, reach }) => x > -reach && x < width + reach && y > -reach && y < height + reach);
    // Only the box that the light reaches is drawn, which keeps large screens smooth.
    if (lit) pen.clearRect(...lit);
    lit = null;
    if (!near.length) return arrivals.size > 0;
    const edge = (side, limit) => Math.max(0, Math.min(limit, Math.round(side)));
    const x0 = edge(Math.min(...near.map(({ x, reach }) => x - reach)), width), x1 = edge(Math.max(...near.map(({ x, reach }) => x + reach)), width);
    const y0 = edge(Math.min(...near.map(({ y, reach }) => y - reach)), height), y1 = edge(Math.max(...near.map(({ y, reach }) => y + reach)), height);
    lit = [x0, y0, x1 - x0, y1 - y0];
    pen.save();
    pen.beginPath();
    pen.rect(...lit);
    pen.clip();
    // The field takes the light, gives way to the words, and the glow goes under both.
    for (const one of near) shine(one, "0, 0, 0", 0.9);
    pen.globalCompositeOperation = "destination-out";
    pen.globalAlpha = 0.85;
    pen.drawImage(words, 0, 0, words.width * grain, words.height * grain);
    pen.globalAlpha = 1;
    pen.globalCompositeOperation = "source-in";
    pen.fillStyle = field;
    pen.fillRect(...lit);
    pen.globalCompositeOperation = "destination-over";
    for (const one of near) shine(one, dark ? "127, 154, 179" : "255, 255, 255", dark ? 0.14 : 0.85);
    pen.restore();
    return arrivals.size > 0;
  };
  new IntersectionObserver((entries) => { lamp.over[entries.at(-1).isIntersecting ? "add" : "delete"](draw); wake(); }).observe(part);
  return (target, delay) => setTimeout(() => {
    const at = box(target), { left, top } = part.getBoundingClientRect();
    arrivals.add({ x: at.x - left, y: at.y - top, reach: Math.min(1100, width * 0.8), start: performance.now() });
    wake();
  }, delay);
}

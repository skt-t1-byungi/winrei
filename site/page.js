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
    ground.push($(".pc .frame"), 560);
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
    night.push($(".view:not(.bad) .frame"), 1660);
  });

  lattice($(".sync"));
  waves($(".flow"));

  // Trust: the reader brings the two halves together, and they lock.
  const floor = lattice($(".trust"));
  follow($(".joint"), (done, joint) => {
    joint.style.setProperty("--gap", 1 - done);
    if (done < 0.97 || joint.classList.contains("locked")) return;
    joint.classList.add("locked");
    floor.push(joint, 330);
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

// The wide lattice behind a part gives way: gently around the pointer, and once in a wide ring from where something has arrived.
function lattice(part) {
  const canvas = part.appendChild(document.createElement("canvas")), pen = canvas.getContext("2d"), dark = part.matches(".check");
  const reach = 380, waves = new Set(), hand = { x: 0, y: 0, toX: 0, toY: 0, near: false, force: 0 }, cuts = 6;
  let width = 0, height = 0, frame = 0, last = 0, lines = [];
  canvas.className = "lattice";
  canvas.setAttribute("aria-hidden", "true");
  new ResizeObserver(() => {
    const dense = Math.min(2, devicePixelRatio);
    width = part.clientWidth; height = part.clientHeight;
    canvas.width = width * dense; canvas.height = height * dense;
    pen.setTransform(dense, 0, 0, dense, 0, 0);
    // The same cell as --hex in style.css
    lines = [];
    for (let y = 0; y < height; y += 192) for (let x = 0; x < width; x += 112)
      for (const [x1, y1, x2, y2] of [[56, 0, 112, 32], [0, 32, 56, 0], [0, 32, 0, 96], [0, 96, 56, 128], [56, 128, 112, 96], [56, 128, 56, 192]])
        lines.push(Array.from({ length: cuts + 1 }, (_, i) => [x + x1 + ((x2 - x1) * i) / cuts, y + y1 + ((y2 - y1) * i) / cuts]));
    draw(performance.now());
    part.classList.add("bent");
  }).observe(part);
  const draw = (now) => {
    const calmPath = new Path2D(), tense = [new Path2D(), new Path2D(), new Path2D()];
    for (const line of lines) {
      let most = 0;
      const bent = line.map(([x, y]) => {
        let dx = 0, dy = 0;
        const push = (ax, ay, distance, by) => { if (distance > 0.1) { dx += (ax / distance) * by; dy += (ay / distance) * by; most = Math.max(most, Math.abs(by)); } };
        if (hand.force > 0.005) {
          const ax = x - hand.x, ay = y - hand.y, far = Math.hypot(ax, ay), q = far / reach;
          if (q < 1) push(ax, ay, far, hand.force * 34 * 3.5 * q * (1 - q * q) ** 2);
        }
        for (const wave of waves) {
          const p = (now - wave.start) / 1900, ax = x - wave.x, ay = y - wave.y, far = Math.hypot(ax, ay), q = (far - wave.reach * (1 - (1 - p) ** 2)) / 210;
          if (p > 0 && Math.abs(q) < 1) push(ax, ay, far, 44 * (1 - p) * (1 - q * q) ** 2);
        }
        return [x + dx, y + dy];
      });
      for (const path of most > 4 ? [calmPath, tense[Math.min(2, Math.floor(most / 9))]] : [calmPath])
        bent.forEach(([x, y], i) => (i ? path.lineTo(x, y) : path.moveTo(x, y)));
    }
    pen.clearRect(0, 0, width, height);
    pen.strokeStyle = "rgba(127, 154, 179, .5)";
    pen.stroke(calmPath);
    tense.forEach((path, i) => { pen.strokeStyle = `rgba(${dark ? "214, 228, 240" : "70, 104, 134"}, ${0.2 * (i + 1)})`; pen.stroke(path); });
  };
  const step = (now) => {
    const passed = Math.min(50, now - last), lag = 1 - Math.exp(-passed / 150);
    last = now;
    hand.x += (hand.toX - hand.x) * lag; hand.y += (hand.toY - hand.y) * lag;
    hand.force += ((hand.near ? 1 : 0) - hand.force) * (1 - Math.exp(-passed / 380));
    for (const wave of waves) if (now - wave.start > 1900) waves.delete(wave);
    draw(now);
    const resting = hand.near ? hand.force > 0.99 && Math.hypot(hand.toX - hand.x, hand.toY - hand.y) < 0.3 : hand.force < 0.005;
    frame = waves.size || !resting ? requestAnimationFrame(step) : 0;
  };
  const wake = () => { if (!frame) { last = performance.now(); frame = requestAnimationFrame(step); } };
  if (matchMedia("(hover: hover)").matches) {
    part.addEventListener("pointermove", ({ clientX, clientY }) => {
      const { left, top } = part.getBoundingClientRect();
      hand.toX = clientX - left; hand.toY = clientY - top;
      if (hand.force < 0.02) { hand.x = hand.toX; hand.y = hand.toY; }
      hand.near = true;
      wake();
    });
    part.addEventListener("pointerleave", () => { hand.near = false; wake(); });
  }
  return {
    push(target, delay) {
      setTimeout(() => {
        const at = box(target), { left, top } = part.getBoundingClientRect();
        waves.add({ x: at.x - left, y: at.y - top, reach: Math.min(1250, width * 0.9), start: performance.now() });
        wake();
      }, delay);
    },
  };
}

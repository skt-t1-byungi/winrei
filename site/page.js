const $ = (selector) => document.querySelector(selector);
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
const soft = (p) => 1 - (1 - p) ** 3; // starts at once and lands softly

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

  // First scene: the code goes over, the app answers, and its picture comes back.
  const stage = $(".stage"), again = $(".again"), score = stage.getAnimations({ subtree: true });
  const ground = hexes($(".scene"));
  const run = () => {
    ground.ring($(".pc .frame"), 560);
    const window_ = $(".pc .frame"), picture = window_.cloneNode(true);
    picture.style.fontSize = getComputedStyle(window_).fontSize;
    carry(picture, box(window_), box($(".shot")), $(".art"), { delay: 1650, time: 850, lift: 70 });
    Promise.all(score.map((part) => part.finished)).then(() => (again.hidden = false));
  };
  scene(stage, $(".screen.pc"), 0.6, 900, run);
  again.addEventListener("click", () => {
    again.hidden = true;
    for (const part of score) { part.cancel(); part.play(); }
    run();
  });

  // Connect: the six digits go over, three and three.
  scene($(".handover"), $(".client .boxes"), 1, 150, () => {
    const layer = $(".pairing"), number = $(".digits").firstChild, range = document.createRange();
    const at = [0, 1, 2, 4, 5, 6];
    layer.querySelectorAll(".boxes i").forEach((slot, i) => {
      range.setStart(number, at[i]); range.setEnd(number, at[i] + 1);
      const digit = document.createElement("b");
      digit.className = "fly"; digit.dataset.display = ""; digit.textContent = range.toString();
      digit.style.fontSize = getComputedStyle(number.parentNode).fontSize;
      const size = parseFloat(getComputedStyle(slot).fontSize) / parseFloat(digit.style.fontSize);
      carry(digit, box(range), box(slot), layer, { delay: 150 + (i % 3) * 130 + (i > 2 ? 520 : 0), time: 600, lift: 100, size, trail: true });
    });
  });

  // Check: what is wrong is found, and the window that is right comes out of it.
  const night = hexes($(".check"), true);
  scene($(".fix"), $(".fix .view"), 0.7, 100, () => {
    const from = box($(".bad .frame")), to = box($(".view:not(.bad) .frame"));
    $(".fix").style.setProperty("--from", `${from.x - to.x}px ${from.y - to.y}px`);
    night.ring($(".view:not(.bad) .frame"), 1550, 480);
  });

  waves($(".flow"));

  // Trust: the reader brings the two halves together, and they lock.
  const floor = hexes($(".trust"));
  follow($(".joint"), (done, joint) => {
    joint.style.setProperty("--gap", 1 - done);
    if (done < 0.97 || joint.classList.contains("locked")) return;
    joint.classList.add("locked");
    floor.ring(joint, 330);
  }, 0.86);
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

// Takes something from one machine to the other in a low arc, over everything between them.
function carry(el, from, to, layer, { delay, time, lift, size = to.width / from.width, trail }) {
  const { left, top } = layer.getBoundingClientRect();
  const place = (e) => [from.x + (to.x - from.x) * e - left, from.y + (to.y - from.y) * e - top - lift * 4 * e * (1 - e)];
  const steps = Array.from({ length: 31 }, (_, i) => i / 30);
  el.classList.add("carried");
  layer.append(el);
  el.animate(steps.map((p) => {
    const [x, y] = place(soft(p));
    const up = trail ? 0 : 4 * soft(p) * (1 - soft(p)); // a window casts a shadow while it is off the screen
    return { visibility: "visible", transform: `translate(${x}px, ${y}px) translate(-50%, -50%) scale(${1 + (size - 1) * soft(p)})`, filter: `drop-shadow(0 ${18 * up}px ${26 * up}px rgba(27, 31, 36, ${0.34 * up}))` };
  }), { delay, duration: time }).finished.then(() => el.remove());
  if (!trail) return;
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg"), line = svg.appendChild(document.createElementNS(svg.namespaceURI, "path"));
  svg.setAttribute("class", "trail");
  line.setAttribute("d", "M" + steps.map((p) => place(p).join(" ")).join("L"));
  line.setAttribute("pathLength", 1);
  layer.append(svg);
  line.animate(steps.map((p) => {
    const head = soft(Math.min(1, p * 1.35)), tail = soft(Math.max(0, p * 1.35 - 0.35));
    return { visibility: "visible", strokeDasharray: `0 ${tail} ${head - tail} 2` };
  }), { delay, duration: time * 1.35 }).finished.then(() => svg.remove());
}

// Two waves out of step become one on the way from the Mac to the PC. Then the changed files go over on it.
function waves(flow) {
  const [far, near] = flow.querySelectorAll("path"), files = flow.querySelectorAll(".line i");
  let sync = 0, phase = 0, met = 0, last = 0, frame = 0, seen = false;
  const height = (x, pc) => {
    const t = Math.min(1, Math.max(0, (x + sync - 1) / 0.72)), s = t * t * (3 - 2 * t);
    return 80 - (44 + (1 - s) * (pc ? 12 : -4)) * (1 - 0.42 * s) * Math.sin(2 * Math.PI * (x * 5 - phase) + (pc ? (1 - s) * 2.5 : 0));
  };
  const step = (now) => {
    const since = met ? now - met : 0, speed = 0.55 * Math.min(1, Math.max(0, (4600 - since) / 1500));
    phase += (speed * Math.min(50, now - last)) / 1000;
    last = now;
    for (const [path, pc] of [[far, true], [near, false]]) {
      let d = "M";
      for (let n = 0; n <= 120; n++) d += `${n * 5} ${height(n / 120, pc).toFixed(1)} `;
      path.setAttribute("d", d);
    }
    files.forEach((file, i) => {
      const p = (since - 150 - i * 420) / 1100;
      file.style.visibility = p > 0 && p < 1 ? "visible" : "";
      if (p > 0 && p < 1) { const x = 1 - (1 - p) ** 2; file.style.left = x * 100 + "%"; file.style.top = height(x, false) / 1.6 + "%"; }
      if (p >= 1) flow.classList.add("got" + i);
    });
    frame = seen && speed ? requestAnimationFrame(step) : 0;
  };
  const wake = () => { if (!frame && seen) { last = performance.now(); frame = requestAnimationFrame(step); } };
  new IntersectionObserver(([{ isIntersecting }]) => { seen = isIntersecting; wake(); }).observe(flow);
  flow.addEventListener("pointerenter", () => { if (met && !frame) { met = performance.now() - 1500; wake(); } });
  follow(flow, (done) => { sync = done; if (done === 1) met ||= performance.now(); });
}

// The hexagons behind a part answer: a ring runs out from where something has arrived, and cells light up under the pointer.
function hexes(part, dark) {
  const canvas = part.appendChild(document.createElement("canvas")), pen = canvas.getContext("2d");
  const rings = new Set(), warm = new Map(), tone = dark ? "214, 228, 240" : "88, 122, 152";
  let width = 0, height = 0, frame = 0, last = 0;
  canvas.className = "hexes";
  canvas.setAttribute("aria-hidden", "true");
  new ResizeObserver(() => {
    const dense = Math.min(2, devicePixelRatio);
    width = part.clientWidth; height = part.clientHeight;
    canvas.width = width * dense; canvas.height = height * dense;
    pen.setTransform(dense, 0, 0, dense, 0, 0);
  }).observe(part);
  // The cells lie on the pattern of the page, which starts at the right edge.
  const cells = (visit) => {
    const x0 = (width % 42) - 42, y0 = dark ? (height % 72) - 72 : 0;
    for (let row = 0, y = y0 + 24; y < height + 24; row++, y += 36) for (let x = x0 + (row % 2 ? 0 : 21); x < width + 21; x += 42) visit(x, y);
  };
  const cell = (x, y, level, color) => {
    pen.beginPath();
    pen.moveTo(x, y - 23); pen.lineTo(x + 20, y - 11.5); pen.lineTo(x + 20, y + 11.5); pen.lineTo(x, y + 23); pen.lineTo(x - 20, y + 11.5); pen.lineTo(x - 20, y - 11.5);
    pen.closePath();
    pen.fillStyle = `rgba(${color}, ${level * 0.13})`; pen.fill();
    pen.strokeStyle = `rgba(${color}, ${level * 0.8})`; pen.stroke();
  };
  const step = (now) => {
    pen.clearRect(0, 0, width, height);
    for (const ring of rings) if (now - ring.start > 1500) rings.delete(ring);
    cells((x, y) => {
      let level = 0, hot = 0;
      for (const ring of rings) {
        const p = (now - ring.start) / 1500, behind = ring.reach * (1 - (1 - p) ** 2.2) - Math.hypot(x - ring.x, y - ring.y);
        if (behind < 0 || behind > 190) continue;
        level = Math.max(level, (1 - p) * (1 - behind / 190));
        if (behind < 40) hot = (1 - p) * (1 - behind / 40);
      }
      const key = x + " " + y, heat = (warm.get(key) ?? 0) - (now - last) / 1100;
      if (heat > 0) { warm.set(key, heat); level = Math.max(level, heat * 0.7); } else warm.delete(key);
      if (level > 0.02) cell(x, y, level, tone);
      if (hot > 0.05 && (x * 7 + y * 3) % 5 < 1) cell(x, y, hot, "216, 60, 70");
    });
    last = now;
    frame = rings.size || warm.size ? requestAnimationFrame(step) : 0;
    if (!frame) pen.clearRect(0, 0, width, height);
  };
  const wake = () => { if (!frame) { last = performance.now(); frame = requestAnimationFrame(step); } };
  if (matchMedia("(hover: hover)").matches) part.addEventListener("pointermove", ({ clientX, clientY }) => {
    const { left, top } = part.getBoundingClientRect();
    cells((x, y) => { const near = 1 - Math.hypot(x - clientX + left, y - clientY + top) / 74; if (near > (warm.get(x + " " + y) ?? 0)) warm.set(x + " " + y, near); });
    wake();
  });
  return {
    ring(target, delay, reach = 1150) {
      setTimeout(() => {
        const at = box(target), { left, top } = part.getBoundingClientRect();
        rings.add({ x: at.x - left, y: at.y - top, reach: Math.min(reach, width * 0.85), start: performance.now() });
        wake();
      }, delay);
    },
  };
}

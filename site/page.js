const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;

// Each part plays once, when it comes into view, and ends as it is without scripts.
const parts = new IntersectionObserver((entries) => {
  for (const { isIntersecting, intersectionRatio, intersectionRect, rootBounds, target } of entries) {
    if (!isIntersecting) continue;
    // A scene waits until enough of it can be seen.
    if (target.matches("[data-seen]") && intersectionRatio < 0.4 && intersectionRect.height < rootBounds.height / 2) continue;
    parts.unobserve(target);
    target.classList.add("seen");
    if (target.matches(".pairing") && !calm) pair(target);
  }
}, { rootMargin: "0px 0px -12% 0px", threshold: [0, 0.1, 0.2, 0.3, 0.4] });
$$("[data-seen], .part, .auto").forEach((el) => parts.observe(el));

// Endless motion runs only on screen, and stops with the button in the first scene.
let held = false;
const loops = [];
function loop(el, draw) {
  let time = 0, last = 0, frame = 0, visible = false;
  const step = (now) => {
    time += Math.min(now - last, 60) / 1000;
    last = now;
    draw?.(time);
    frame = requestAnimationFrame(step);
  };
  const update = () => {
    const run = visible && !held;
    el.classList.toggle("live", run);
    if (run === Boolean(frame)) return;
    if (run) { last = performance.now(); frame = requestAnimationFrame(step); }
    else { cancelAnimationFrame(frame); frame = 0; }
  };
  new IntersectionObserver(([entry]) => { visible = entry.isIntersecting; update(); }).observe(el);
  loops.push(update);
}

if (!calm) {
  loop($(".scene"), story());
  loop($(".fix"), clock($$(".fix .time")));
  loop($(".flow"), waves());

  const hold = $(".hold");
  hold.hidden = false;
  hold.addEventListener("click", () => {
    held = !held;
    hold.setAttribute("aria-pressed", held);
    loops.forEach((update) => update());
  });
}

for (const el of $$(".hexed")) {
  el.addEventListener("pointermove", (event) => {
    if (event.pointerType !== "mouse") return;
    const box = el.getBoundingClientRect();
    el.style.setProperty("--x", `${event.clientX - box.left}px`);
    el.style.setProperty("--y", `${event.clientY - box.top}px`);
    el.classList.add("near");
  });
  el.addEventListener("pointerleave", () => el.classList.remove("near"));
}

function clock(times, start = 43) {
  let shown;
  return (time) => {
    const now = `00:${start + (Math.floor(time) % 17)}`;
    if (now !== shown) times.forEach((el) => (el.textContent = now));
    shown = now;
  };
}

// First scene: the request, the work, the window on the PC and its picture back on the Mac.
function story() {
  const stage = $(".stage"), ask = $(".ask"), steps = $$(".work li"), wires = $$(".pulse path");
  const text = ask.textContent, typed = document.createElement("span"), caret = document.createElement("i"), rest = document.createElement("span");
  caret.className = "caret";
  rest.className = "rest";
  ask.replaceChildren(typed, caret, rest);
  const tick = clock($$(".desktop .time"));
  $(".shot .time").textContent = "00:44";

  const begin = 0.9, end = 19;
  const done = [3.4, 5.4, 6.4, 8.6]; // the four steps
  const at = { asking: [0, 2.7], old: [0, 4.3], closed: [4.3, 5.9], look: [7.3, 8.8], got: [8.6, end], said: [9.2, end], sending: [3.4, 4.5], back: [7.8, 8.8] };
  let before = "", letters = -1;

  return (time) => {
    const now = time % end;
    const state = Object.keys(at).filter((key) => now >= at[key][0] && now < at[key][1]).join(" ");
    if (state !== before) stage.dataset.at = before = state;
    stage.classList.add("run");

    const count = Math.round(Math.min(1, Math.max(0, (now - begin) / 1.4)) * text.length);
    if (count !== letters) {
      letters = count;
      typed.textContent = text.slice(0, count);
      rest.textContent = text.slice(count);
    }
    steps.forEach((step, i) => {
      step.classList.toggle("done", now >= done[i]);
      step.classList.toggle("now", now < done[i] && now >= (done[i - 1] ?? 2.7));
    });
    tick(Math.max(0, now - 5.9));

    const going = (now - at.sending[0]) / 1.1, coming = now - at.back[0];
    const way = going > 0 && going < 1 ? going : coming > 0 && coming < 1 ? 1 - coming : -1;
    wires.forEach((wire) => {
      wire.parentNode.style.opacity = way < 0 ? 0 : 1;
      wire.style.strokeDashoffset = 12 - way * 112;
    });
  };
}

// The code settles digit by digit, and the clock runs down to the time in the page.
function pair(root) {
  const digits = $(".digits", root), code = digits.textContent, clock = $("[data-clock]", root);
  const [m, s] = clock.textContent.split(":").map(Number), end = m * 60 + s, start = performance.now();
  requestAnimationFrame(function step(now) {
    const time = now - start, fixed = Math.floor((time - 250) / 110);
    if (Math.floor(time / 45) !== Math.floor((time - 17) / 45) || fixed >= code.length)
      digits.textContent = [...code].map((c, i) => (c === " " || i < fixed ? c : Math.floor(Math.random() * 10))).join("");
    const t = Math.min(1, Math.max(0, (time - 900) / 1300));
    const left = Math.round(120 - (120 - end) * (1 - (1 - t) ** 3));
    clock.textContent = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
    if (t < 1) requestAnimationFrame(step);
  });
}

// Two waves out of step become one on the way from the Mac to the PC.
function waves() {
  const [far, near] = $$(".flow path");
  const line = (time, pc) => {
    let d = "M";
    for (let i = 0; i <= 120; i++) {
      const x = i / 120, t = Math.min(1, x / 0.72), s = t * t * (3 - 2 * t);
      const height = (44 + (1 - s) * (pc ? 12 : -4)) * (1 - 0.42 * s);
      d += `${(x * 600).toFixed(1)} ${(80 - height * Math.sin(2 * Math.PI * (x * 5 - time * 0.45) + (pc ? (1 - s) * 2.5 : 0))).toFixed(1)} `;
    }
    return d;
  };
  return (time) => {
    far.setAttribute("d", line(time, true));
    near.setAttribute("d", line(time, false));
  };
}

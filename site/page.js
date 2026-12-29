const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
const calm = matchMedia("(prefers-reduced-motion: reduce)");

// Published files and documents
const release = window.WINREI ?? {};
const out = Boolean(release.mac && release.windows);
for (const el of $$("[data-get]")) {
  if (!out) continue;
  const link = document.createElement("a");
  link.className = "btn";
  link.href = release[el.dataset.get];
  link.textContent = el.textContent;
  el.replaceWith(link);
}
for (const el of $$("[data-when]")) el.hidden = (el.dataset.when === "out") !== out;
for (const el of $$("[data-version]")) el.textContent = release.version ?? "";
for (const el of $$("[data-doc]")) {
  const url = release.docs?.[el.dataset.doc];
  if (url) { el.href = url; el.hidden = false; }
}

// The seams draw themselves once.
const seams = new IntersectionObserver((entries) => {
  for (const { isIntersecting, target } of entries) {
    if (!isIntersecting) continue;
    target.classList.add("seen");
    seams.unobserve(target);
  }
}, { rootMargin: "0px 0px -8% 0px" });
$$(".seamed").forEach((el) => seams.observe(el));

// The session. Every line has its place from the start, so nothing moves when
// one appears. A half step is the answer to a command.
for (const stage of $$("[data-demo]")) {
  const lines = $$(".session [data-at]", stage);
  const win = $(".win", stage), wire = $(".line", stage), label = $("[data-wire]", stage);
  const range = $("input", stage), button = $(".play", stage), names = $$(".scrub li", stage);
  const score = [[0, 0], [1, 1100], [2, 2500], [2.5, 4300], [3, 5300], [3.5, 6000], [4, 7300], [4.5, 8200], [5, 9200]];
  const last = score.length - 1;
  let timer, playing = false, at = 5;

  function show(step, moving) {
    const before = at;
    at = step;
    for (const line of lines) line.classList.toggle("later", Number(line.dataset.at) > step);
    const whole = Math.floor(step);
    win.classList.toggle("cut", step < 3);
    win.classList.toggle("gone", whole === 2);
    win.classList.toggle("open", moving && before < 3 && step === 3);
    win.classList.toggle("shot", moving && step === 4);
    wire.classList.toggle("go", moving && (step === 2 || step === 3));
    wire.classList.toggle("back", moving && (step === 2.5 || step === 4));
    label.textContent = moving ? label.getAttribute(`data-${step}`) ?? label.getAttribute(`data-${whole}`) ?? "" : "";
    range.value = whole;
    range.setAttribute("aria-valuetext", names[whole].textContent);
    stage.style.setProperty("--p", whole / 5);
    names.forEach((name, i) => name.classList.toggle("now", i === whole));
  }
  function mode(on) {
    playing = on;
    stage.classList.toggle("playing", on);
    $("span", button).textContent = on ? stage.dataset.pause : at >= 5 ? stage.dataset.replay : stage.dataset.play;
  }
  function stop() { clearTimeout(timer); mode(false); }
  function play(index) {
    show(score[index][0], true);
    if (index === last) return stop();
    mode(true);
    timer = setTimeout(play, score[index + 1][1] - score[index][1], index + 1);
  }
  // Choosing a step shows it with its answer.
  range.addEventListener("input", () => { stop(); const n = Number(range.value); show(n > 1 && n < 5 ? n + .5 : n, false); mode(false); });
  button.addEventListener("click", () => {
    if (playing) return stop();
    play(at >= 5 ? 0 : score.findIndex(([step]) => step > at));
  });

  if (calm.matches) { show(5, false); mode(false); stage.dataset.ready = ""; continue; }
  show(0, false);
  mode(false);
  stage.dataset.ready = "";
  const start = new IntersectionObserver(([entry]) => {
    if (!entry.isIntersecting) return;
    start.disconnect();
    if (!playing && at === 0) timer = setTimeout(play, 900, 1);
  }, { threshold: .4 });
  start.observe(stage);
}

// The code in the setup section runs down while it is on screen, as on the PC.
for (const timer of $$(".timer")) {
  if (calm.matches) break;
  const clock = $("[data-clock]", timer);
  let left = 120, tick;
  new IntersectionObserver(([entry]) => {
    clearInterval(tick);
    if (entry.isIntersecting) tick = setInterval(() => {
      left = left > 0 ? left - 1 : 120;
      clock.textContent = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
      timer.style.setProperty("--left", left / 120);
    }, 1000);
  }).observe(timer);
}

for (const button of $$(".copy")) {
  const text = button.textContent;
  button.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText($("[data-copy-text]").textContent); } catch { return getSelection().selectAllChildren($("[data-copy-text]")); }
    button.textContent = button.dataset.done;
    setTimeout(() => { button.textContent = text; }, 1800);
  });
}

const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;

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

// Each part plays once, when it comes into view, and ends as it is without scripts.
const parts = new IntersectionObserver((entries) => {
  for (const { isIntersecting, target } of entries) {
    if (!isIntersecting) continue;
    parts.unobserve(target);
    target.classList.add("seen");
    const clock = target.querySelector("[data-clock]");
    if (clock && !calm) run(clock);
  }
}, { rootMargin: "0px 0px -22% 0px" });
$$("[data-seen], .part, .stop").forEach((el) => parts.observe(el));
setTimeout(() => $$("[data-start]").forEach((el) => el.classList.add("seen")), 60);

// From two minutes to the time in the page, together with its ruler.
function run(clock) {
  const [m, s] = clock.textContent.split(":").map(Number);
  const end = m * 60 + s, start = performance.now() + 700, time = 1300;
  requestAnimationFrame(function step(now) {
    const t = Math.min(1, Math.max(0, (now - start) / time));
    const left = Math.round(120 - (120 - end) * (1 - (1 - t) ** 3));
    clock.textContent = `${Math.floor(left / 60)}:${String(left % 60).padStart(2, "0")}`;
    if (t < 1) requestAnimationFrame(step);
  });
}

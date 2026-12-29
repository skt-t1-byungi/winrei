const $ = (selector) => document.querySelector(selector);
const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;

// The download comes into the bar when the buttons of the first scene have left.
new IntersectionObserver(([{ isIntersecting, boundingClientRect }]) => {
  document.body.classList.toggle("past", !isIntersecting && boundingClientRect.top < 200);
}, { rootMargin: "-80px 0px 0px" }).observe($(".lead .buttons"));

if (!calm) {
  // The first scene leaves time to read the title.
  const stage = $(".stage"), again = $(".again"), score = stage.getAnimations({ subtree: true });
  const settle = () => Promise.all(score.map((part) => part.finished)).then(() => (again.hidden = false));
  scene(stage, $(".screen.pc"), 0.6, 900, settle);
  again.addEventListener("click", () => {
    again.hidden = true;
    for (const part of score) { part.cancel(); part.play(); }
    settle();
  });

  scene($(".pairing"), $(".client .boxes"), 1, 200);
  scene($(".fix"), $(".fix .view"), 0.7, 150);
  follow($(".flow"), waves);
  follow($(".joint"), (done, joint) => {
    joint.style.setProperty("--gap", 1 - done);
    joint.classList.toggle("locked", done === 1);
  });
}

// Plays the animations of a scene once, when enough of what they are about can be seen, after a rest.
function scene(el, subject, share, rest, then) {
  let since;
  const watch = new IntersectionObserver((entries) => {
    const { intersectionRatio, intersectionRect, rootBounds, time } = entries.at(-1);
    since ??= time; // the first frame of the page
    if (intersectionRatio < share && intersectionRect.height < rootBounds.height * 0.6) return;
    watch.disconnect();
    setTimeout(() => { el.classList.add("play"); then?.(); }, Math.max(150, rest - (time - since)));
  }, { rootMargin: "-80px 0px -10% 0px", threshold: [0.1, 0.2, 0.3, 0.4, share] });
  watch.observe(subject);
}

// Ties a drawing to the scrolling: 0 as it comes up from the bottom edge, 1 once all of it is well in view. It never goes back.
function follow(el, draw) {
  let done = 0, last = 0, frame = 0;
  const step = (now) => {
    const { top, height } = el.getBoundingClientRect();
    const to = Math.min(1, Math.max(done, (innerHeight - top - height * 0.35) / (height * 0.65 + innerHeight * 0.14)));
    done += (to - done) * (1 - Math.exp((last - now) / 70));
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

// Two waves out of step become one on the way from the Mac to the PC.
function waves(done, flow) {
  flow.querySelectorAll("path").forEach((path, i) => {
    const pc = i === 0;
    let d = "M";
    for (let n = 0; n <= 120; n++) {
      const x = n / 120, t = Math.min(1, Math.max(0, (x + done - 1) / 0.72)), s = t * t * (3 - 2 * t);
      const height = (44 + (1 - s) * (pc ? 12 : -4)) * (1 - 0.42 * s);
      d += `${(x * 600).toFixed(1)} ${(80 - height * Math.sin(2 * Math.PI * (x * 5 + (1 - done) * 0.8) + (pc ? (1 - s) * 2.5 : 0))).toFixed(1)} `;
    }
    path.setAttribute("d", d);
  });
}

// Lets a name glide from the list where it was pressed into the head of its
// page, and back. Browsers without transitions between pages just open it.
(() => {
  const idOf = (address) => /\/entities\/(\d+)$/.exec(new URL(address).pathname)?.[1];
  const head = () => document.querySelector("[data-glide]");
  let pressed;
  addEventListener("click", (e) => (pressed = e.target.closest?.("a[href]")), true);

  // Only one element of a page can carry the name of the transition.
  let lent;
  const lend = (link, transition) => {
    if (!link || link.closest("svg") || link.getClientRects().length !== 1) return;
    const own = head();
    if (own) own.style.viewTransitionName = "none";
    link.style.viewTransitionName = "called";
    lent = transition;
    transition.finished.finally(() => {
      // A page that the browser kept ends the way out only when it is back.
      if (lent !== transition) return;
      link.style.viewTransitionName = "";
      if (own) own.style.viewTransitionName = "";
    });
  };
  addEventListener("pageswap", (e) => {
    const to = e.activation?.entry?.url;
    if (!e.viewTransition || !to || !pressed || idOf(to) === undefined || idOf(pressed.href) !== idOf(to)) return;
    lend(pressed, e.viewTransition);
  });
  addEventListener("pagereveal", (e) => {
    // A page that the browser kept still knows the link, but not always where
    // the reader comes from.
    const from = globalThis.navigation?.activation?.from?.url ?? pressed?.href;
    const id = from && idOf(from);
    if (!e.viewTransition || !id || head()) return;
    // The link that was pressed, if the browser kept the page, or the first one
    // that the reader sees. The chart holds others for screen readers.
    const seen = (a) => {
      const { top, bottom } = a.getBoundingClientRect();
      return idOf(a.href) === id && !a.closest("svg, .timeline-data") && a.checkVisibility() && top < innerHeight && bottom > 0;
    };
    const back = [pressed, ...document.querySelectorAll("main a[href]")].find((a) => a && seen(a));
    lend(back, e.viewTransition);
  });

  // On a narrow screen the sections, and the parts of a page, are a row that
  // scrolls. The current one is in view.
  document.addEventListener("DOMContentLoaded", () => {
    for (const row of document.querySelectorAll(".nav, .parts")) {
      const here = row.querySelector("[aria-current]");
      if (!here || row.scrollWidth <= row.clientWidth) continue;
      const [box, at] = [row.getBoundingClientRect(), here.getBoundingClientRect()];
      row.scrollLeft += at.left - box.left - (box.width - at.width) / 2;
    }
  });
})();

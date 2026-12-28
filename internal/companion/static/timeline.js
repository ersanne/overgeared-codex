// Makes the land a slider over the chapters read. Pressing or dragging moves the
// line of light along the ridge, the fire with it, and letting go opens that
// chapter. Without this script the form behind the chapter does the same.
(() => {
  document.documentElement.classList.add("js");
  const timeline = document.querySelector(".timeline");
  if (!timeline) return;
  const plot = timeline.querySelector("[data-plot]");
  const when = plot.querySelector("[data-when]");
  const to = Number(timeline.dataset.to);
  const view = Number(timeline.dataset.view);
  const own = "own" in timeline.dataset;
  let cursor = view;
  let dragging = false;

  // The parts of the drawing change when the reader chooses other characters.
  let series, steps, part;
  const read = () => {
    part = Object.fromEntries(["flag", "read", "edge", "ghost", "level-now", "summit"].map((name) => [name, plot.querySelector(`[data-${name}]`)]));
    series = [...timeline.querySelectorAll("[data-series]")].map((s) => ({
      name: s.dataset.series,
      id: s.dataset.id,
      points: [...s.querySelectorAll("[data-level]")].map((p) => [Number(p.dataset.chapter), Number(p.dataset.level)]),
    }));
    // The edge of the ridge in front is made of steps: where each begins, and how
    // high it is.
    steps = [];
    let x = 0;
    for (const [, op, a, b] of (part.edge?.getAttribute("d") ?? "").matchAll(/([MHV])([\d.]+)(?: ([\d.]+))?/g)) {
      if (op === "H") x = Number(a);
      else steps.push(op === "M" ? [(x = Number(a)), Number(b)] : [x, Number(a)]);
    }
  };
  read();
  const xOf = (n) => (to > 1 ? ((n - 1) / (to - 1)) * 1000 : 1000);
  const yOf = (x) => steps.filter(([from]) => from <= x + 0.05).pop()?.[1] ?? 1000;
  const chapterAt = (clientX) => {
    const box = plot.getBoundingClientRect();
    return Math.min(to, Math.max(1, Math.round(1 + ((clientX - box.left) / box.width) * (to - 1))));
  };

  // The level in force at a chapter, or null before the first stated one.
  const levelAt = (s, n) => s.points.filter(([chapter]) => chapter <= n).pop()?.[1] ?? null;

  // Levels elsewhere on the page go along. A level is one that a chapter states,
  // never one between two.
  let stated;
  const collect = () => {
    stated = new Map([part["level-now"], ...document.querySelectorAll("[data-now], [data-level-of]")].filter(Boolean).map((e) => [e, e.textContent]));
  };
  collect();
  const follow = (n) => {
    for (const [e, text] of stated) {
      const s = e === part["level-now"] ? series[0] : "now" in e.dataset ? (own ? series[0] : undefined) : series.find((s) => s.id === e.dataset.levelOf);
      if (s) e.textContent = n === view ? text : (levelAt(s, n) ?? "–");
    }
  };

  // Whoever is pointed at, by their place among the series, comes forward in the
  // graph and in the list of names above it.
  let lit = null;
  const light = (i) => {
    if (i === lit) return;
    lit = i;
    plot.classList.toggle("lit", i !== null);
    for (const e of document.querySelectorAll("[data-who]")) e.classList.toggle("on", e.dataset.who === "s" + (i + 1) && i !== null);
  };
  // The one whose line is nearest to the pointer, or null far above all of them.
  const nearest = (e, n) => {
    if (series.length < 2 || !plot.querySelector(".course") || document.body.classList.contains("sunk")) return null;
    const box = plot.getBoundingClientRect();
    const top = Number(timeline.dataset.max);
    const ways = series.map((s, i) => [i, levelAt(s, n)]).filter(([, level]) => level !== null)
      .map(([i, level]) => [i, box.bottom - (level / top) * box.height - e.clientY]);
    if (ways.length === 0 || ways.every(([, way]) => way > 40)) return null;
    return ways.reduce((a, b) => (Math.abs(b[1]) < Math.abs(a[1]) ? b : a))[0];
  };
  const named = (e) => {
    const who = e.target.closest?.(".roster [data-who]");
    return who ? Number(who.dataset.who.slice(1)) - 1 : null;
  };
  for (const type of ["pointerover", "focusin"]) {
    document.querySelector(".roster")?.addEventListener(type, (e) => (e.pointerType ?? "mouse") === "mouse" && light(named(e)));
  }
  for (const type of ["pointerleave", "focusout"]) document.querySelector(".roster")?.addEventListener(type, () => light(null));

  const spoken = (n) =>
    ["Chapter " + n, ...series.filter((s) => levelAt(s, n) !== null).map((s) => `${s.name} level ${levelAt(s, n)}`)].join(", ");

  const move = (n) => {
    cursor = n;
    const x = xOf(n);
    const day = to > 1 ? (n - 1) / (to - 1) : 1;
    for (const e of document.querySelectorAll("[data-number]")) e.textContent = n;
    part.flag?.setAttribute("x", x / 10 + "%");
    part.flag?.setAttribute("y", yOf(x) / 10 + "%");
    part.read?.setAttribute("width", x);
    // land.go lights the fire by the same numbers.
    document.querySelector("[data-day]")?.setAttribute("opacity", 0.3 + 0.7 * day);
    part.summit?.classList.toggle("past", x > 985);
    timeline.classList.toggle("moving", n !== view);
    when.hidden = n === view && !dragging;
    if (!when.hidden) say(n);
    follow(n);
    plot.setAttribute("aria-valuenow", n);
    plot.setAttribute("aria-valuetext", spoken(n));
  };
  const say = (n) => {
    const level = lit === null ? null : levelAt(series[lit], n);
    when.textContent = "Chapter " + n + (level === null ? "" : `: ${series[lit].name} ${level}`);
    const { width } = plot.getBoundingClientRect();
    const half = when.offsetWidth / 2 + 4;
    when.style.left = Math.min(width - half, Math.max(half, (xOf(n) / 1000) * width)) + "px";
  };

  const ghost = (n) => {
    const off = n === null || n === cursor;
    part.ghost?.toggleAttribute("hidden", off);
    when.hidden = off && cursor === view;
    if (off) return;
    part.ghost?.setAttribute("x", xOf(n) / 10 + "%");
    say(n);
  };

  const open = () => {
    if (cursor === view) return;
    let page = timeline.dataset.page;
    // The page of a chapter follows the cursor to the chapter it moves to.
    if (page.startsWith("/chapters/")) page = "/chapters/" + cursor;
    location.assign((document.documentElement.dataset.base ?? "") + "/" + cursor + page);
  };

  for (const [name, value] of Object.entries({
    role: "slider", tabindex: "0", "aria-label": "Chapter", "aria-valuemin": 1,
    "aria-valuemax": to, "aria-valuenow": view, "aria-valuetext": spoken(view),
  })) plot.setAttribute(name, value);

  plot.addEventListener("pointerdown", (e) => {
    if (e.button !== 0 || e.target.closest("a")) return;
    dragging = true;
    plot.setPointerCapture(e.pointerId);
    light(null);
    ghost(null);
    move(chapterAt(e.clientX));
  });
  plot.addEventListener("pointermove", (e) => {
    const n = chapterAt(e.clientX);
    if (dragging) return move(n);
    if (e.pointerType !== "mouse" || cursor !== view) return;
    light(nearest(e, n));
    ghost(e.target.closest("a") ? null : n);
  });
  plot.addEventListener("pointerup", () => {
    if (!dragging) return;
    dragging = false;
    when.hidden = cursor === view;
    open();
  });
  plot.addEventListener("pointercancel", () => {
    dragging = false;
    move(view);
  });
  plot.addEventListener("pointerleave", () => {
    if (dragging) return;
    light(null);
    ghost(null);
  });

  const by = { ArrowLeft: -1, ArrowRight: 1, PageDown: -50, PageUp: 50 };
  plot.addEventListener("keydown", (e) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return;
    let n = null;
    if (e.key in by) n = cursor + by[e.key] * (e.shiftKey && e.key.startsWith("Arrow") ? 10 : 1);
    else if (e.key === "Home") n = 1;
    else if (e.key === "End") n = to;
    else if (e.key === "Escape") n = view;
    else if (e.key === "Enter" && e.target === plot) open();
    else return;
    e.preventDefault();
    if (n !== null) move(Math.min(to, Math.max(1, n)));
  });

  // Whose levels the land shows is chosen on a page of its own. It opens beside
  // the land instead, and every choice shows there at once.
  const redraw = (page) => {
    const fresh = page.querySelector(".timeline");
    if (!fresh) throw new Error("the answer has no timeline");
    // Whatever marks the followed characters elsewhere on the page.
    const marks = [...document.querySelectorAll("[data-live]")];
    const now = [...page.querySelectorAll("[data-live]")];
    plot.querySelector(".ridges").replaceWith(fresh.querySelector(".ridges"));
    timeline.querySelector(".timeline-data").replaceWith(fresh.querySelector(".timeline-data"));
    if (marks.length === now.length) marks.forEach((m, i) => m.replaceWith(now[i]));
    light(null);
    read();
    collect();
    move(cursor);
  };

  const choosing = (form, drawn) => {
    const boxes = [...form.querySelectorAll("input[name=who]")];
    const rows = [...form.querySelectorAll("[data-search]")];
    const most = Number(form.dataset.most);
    const find = form.querySelector("[data-find]");
    const plain = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").replace(/[‘’]/g, "'").toLowerCase();
    const words = rows.map((row) => plain(row.dataset.search));
    const count = () => {
      const n = boxes.filter((b) => b.checked).length;
      for (const b of boxes) b.disabled = n >= most && !b.checked;
      form.querySelector("[data-count]").textContent = n >= most ? `${n} chosen. Take one off to add another.` : `${n} chosen.`;
    };
    // The rows take the colours and the checks of the lines in the chart.
    const mark = (page) => {
      const lines = new Map([...page.querySelectorAll("[data-follows]")].map((s, i) => [s.dataset.follows, "s" + (i + 1)]));
      for (const b of boxes) {
        b.checked = lines.has(b.value);
        b.closest("label").className = lines.get(b.value) ?? "";
      }
      count();
    };
    // One request at a time, because each builds on the choice before it.
    let last = Promise.resolve();
    const send = (body) => {
      body.set("page", timeline.dataset.page);
      last = last.then(async () => {
        const answer = await fetch(form.action, { method: "POST", body: new URLSearchParams(body) });
        if (!answer.ok) throw new Error(`status ${answer.status}`);
        const page = new DOMParser().parseFromString(await answer.text(), "text/html");
        mark(page);
        redraw(page);
        if (!body.has("by")) return;
        // Whom a button chose stands at the top, whatever was searched for.
        find.value = "";
        look();
        const list = rows[0].parentElement;
        list.prepend(...rows.filter((row) => row.querySelector(":checked")));
        list.scrollTop = 0;
      }).catch(() => form.submit());
    };
    form.addEventListener("change", (e) => {
      if (e.target.name !== "who") return;
      count();
      send(new FormData(form));
    });
    form.addEventListener("submit", (e) => {
      if (e.submitter?.name !== "by") return;
      e.preventDefault();
      send(new FormData(form, e.submitter));
    });
    find.hidden = false;
    // The Enter key would press the first button of the form.
    find.addEventListener("keydown", (e) => e.key === "Enter" && e.preventDefault());
    const look = () => {
      const typed = plain(find.value).split(/\s+/).filter(Boolean);
      rows.forEach((row, i) => (row.hidden = !typed.every((w) => words[i].includes(w))));
      form.querySelector("[data-nobody]").hidden = rows.some((row) => !row.hidden);
    };
    find.addEventListener("input", look);
    form.querySelector("[data-send]").hidden = true;
    if (drawn) mark(drawn);
    else count();
  };

  let panel, pick;
  document.addEventListener("click", async (e) => {
    const link = e.target.closest?.("[data-pick]");
    if (!link || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || !("popover" in HTMLElement.prototype)) return;
    e.preventDefault();
    pick = link;
    if (panel) return panel.showPopover();
    try {
      const answer = await fetch(pick.href);
      const form = new DOMParser().parseFromString(await answer.text(), "text/html").querySelector("[data-whom]");
      if (!answer.ok || !form) throw new Error("nothing to choose from");
      panel = Object.assign(document.createElement("div"), { className: "whom-panel", popover: "auto" });
      panel.setAttribute("role", "dialog");
      panel.setAttribute("aria-labelledby", "whom-title");
      const head = document.createElement("header");
      const close = Object.assign(document.createElement("button"), { type: "button", textContent: "Close" });
      close.addEventListener("click", () => panel.hidePopover());
      head.append(Object.assign(document.createElement("h2"), { id: "whom-title", textContent: "Whose levels the timeline shows" }), close);
      panel.append(head, document.adoptNode(form));
      document.body.append(panel);
      choosing(form, timeline);
      panel.addEventListener("toggle", (t) => t.newState === "closed" && pick.focus({ preventScroll: true }));
      panel.showPopover();
      if (matchMedia("(pointer: fine)").matches) form.querySelector("[data-find]").focus({ preventScroll: true });
    } catch {
      location.assign(pick.href);
    }
  });
  const whom = document.querySelector("main [data-whom]");
  if (whom) {
    choosing(whom);
    whom.querySelector("[data-send]").hidden = false;
  }

  // A first screen scrolls away with its land. The land then stays as the low
  // horizon of the other pages, so the chapters are always in reach.
  const opening = document.querySelector(".opening");
  if (opening) {
    new IntersectionObserver(([e]) => document.body.classList.toggle("sunk", !e.isIntersecting && e.boundingClientRect.top < 0), { rootMargin: "-32% 0px 0px" }).observe(opening);
  }

  // Coming back to the page from the history shows its own chapter again.
  addEventListener("pageshow", () => move(view));
})();

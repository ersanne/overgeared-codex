// Lets the reader move the factions of the map. Their people come along by the
// forces that placed them (see settle in realm.go), and the browser keeps where
// the factions were put. The small map of the home page only shows it.
(() => {
  const map = document.querySelector("[data-realm]");
  if (!map) return;
  const small = map.classList.contains("small");
  const W = Number(map.dataset.w);
  const H = Number(map.dataset.h);
  const reset = document.querySelector("[data-reset]");
  const calm = matchMedia("(prefers-reduced-motion: reduce)");
  const nodes = [...map.querySelectorAll("[data-node]")].map((el) => {
    const [, x, y] = el.getAttribute("transform").match(/\(([-\d.]+) ([-\d.]+)\)/).map(Number);
    return { el, x, y, homeX: x, homeY: y, r: Number(el.dataset.node), house: el.dataset.house, name: el.querySelector("text"), letters: [...el.querySelector("text")?.textContent ?? ""].length, sides: [] };
  });
  for (const el of map.querySelectorAll("[data-ground]")) nodes.find((n) => n.house === el.dataset.ground).ground = el;
  const lines = [...map.querySelectorAll("[data-a]")].map((el) => ({
    el, a: nodes[el.dataset.a], b: nodes[el.dataset.b], tie: el.classList.contains("tie-in"),
  }));
  for (const l of lines) if (l.tie) l.b.sides.push(l.a);
  const houses = nodes.filter((n) => n.house);
  const people = nodes.filter((n) => !n.house);

  const store = "codex-realm-1440x600";
  let kept = {};
  try {
    kept = JSON.parse(localStorage.getItem(store)) ?? {};
  } catch {
    // Without storage the factions stay moved until the page is left.
  }
  const keep = () => {
    if (reset) reset.hidden = Object.keys(kept).length === 0;
    try {
      localStorage.setItem(store, JSON.stringify(kept));
    } catch {
      // See above.
    }
  };

  const inside = (n, x, y) => {
    const side = n.house ? 100 : 20;
    const top = n.house ? n.r + 4 : 14;
    [n.x, n.y] = [Math.min(Math.max(x, side), W - side), Math.min(Math.max(y, top), H - top - (n.house ? 22 : 0))];
  };
  const put = (n, x, y) => {
    const [fromX, fromY] = [n.x, n.y];
    inside(n, x, y);
    for (const p of people) {
      if (p.sides.includes(n)) inside(p, p.x + (n.x - fromX) / p.sides.length, p.y + (n.y - fromY) / p.sides.length);
    }
  };

  // One step of the forces on the people, no longer than heat. It returns the
  // longest way that somebody went.
  const step = (heat) => {
    const moves = people.map((p) => {
      let dx = (W / 2 - p.x) * 0.002;
      let dy = (H / 2 - p.y) * 0.005;
      for (const o of nodes) {
        if (o === p) continue;
        const ex = (p.x - o.x) * 0.75;
        const ey = p.y - o.y;
        const d = Math.hypot(ex, ey) + 0.01;
        const f = (o.house ? 3500 : 900) / (d * d) + Math.max(0, p.r + o.r + 13 - d) / 2;
        dx += (ex / d) * f;
        dy += (ey / d) * f;
      }
      for (const h of houses) {
        const low = h.y + h.r + 26 + p.r;
        if (p.y > h.y && p.y < low && Math.abs(p.x - h.x) < h.letters * 5.6 + p.r) dy += (low - p.y) / 2;
      }
      for (const s of p.sides) {
        const ex = p.x - s.x;
        const ey = p.y - s.y;
        const d = Math.hypot(ex, ey) + 0.01;
        const f = (d - s.r - 34) * 0.12;
        dx -= (ex / d) * f;
        dy -= (ey / d) * f;
      }
      const length = Math.hypot(dx, dy) + 0.01;
      const share = Math.min(length, heat) / length;
      return [dx * share, dy * share];
    });
    people.forEach((p, i) => inside(p, p.x + moves[i][0], p.y + moves[i][1]));
    return Math.max(0, ...moves.map(([dx, dy]) => Math.hypot(dx, dy)));
  };

  const at = (n) => n.x.toFixed(1) + " " + n.y.toFixed(1);
  const draw = () => {
    for (const n of nodes) {
      n.el.setAttribute("transform", `translate(${at(n)})`);
      n.ground?.setAttribute("cx", n.x.toFixed(1));
      n.ground?.setAttribute("cy", n.y.toFixed(1));
    }
    for (const { el, a, b, tie } of lines) {
      const bend = 0.12;
      const middle = { x: (a.x + b.x) / 2 + (b.y - a.y) * bend, y: (a.y + b.y) / 2 - (b.x - a.x) * bend };
      el.setAttribute("d", tie ? `M${at(a)}L${at(b)}` : `M${at(a)}Q${at(middle)} ${at(b)}`);
    }
  };

  // Writes the names that have room, as name in realm.go does.
  const widths = new Map();
  const label = () => {
    if (small) return;
    const taken = houses.flatMap((n) => {
      const half = (widths.get(n) ?? widths.set(n, n.name.getComputedTextLength()).get(n)) / 2 + 4;
      const r = 0.6 * n.r;
      return [[n.x - r, n.y - r, n.x + r, n.y + r], [n.x - half, n.y + n.r + 2, n.x + half, n.y + n.r + 23]];
    });
    for (const p of people) taken.push([p.x - p.r, p.y - p.r, p.x + p.r, p.y + p.r]);
    for (const p of people) {
      const width = [...p.name.textContent].length * 8 + 2;
      const gap = p.r + 4;
      const places = [[gap, 5, 0, "start"], [-gap, 5, 1, "end"], [0, gap + 11, 0.5, "middle"], [0, -gap - 1, 0.5, "middle"]];
      const quiet = !places.some(([dx, dy, start, anchor]) => {
        const left = p.x + dx - start * width;
        const box = [left, p.y + dy - 13, left + width, p.y + dy + 3];
        if (box[0] < 0 || box[2] > W || box[1] < 0 || box[3] > H || taken.some((t) => box[0] < t[2] && t[0] < box[2] && box[1] < t[3] && t[1] < box[3])) return false;
        taken.push(box);
        p.name.setAttribute("x", dx);
        p.name.setAttribute("y", dy);
        p.name.setAttribute("text-anchor", anchor);
        return true;
      });
      p.el.classList.toggle("quiet", quiet);
    }
  };

  // Lets the people come to rest, before the eyes of the reader or at once.
  let frame = 0;
  let heat = 0;
  const settle = (watched) => {
    heat = 14;
    if (!watched || calm.matches) {
      for (let i = 0; i < 250 && step(heat) > 0.3; i++) heat = Math.max(0.3, heat * 0.985);
      draw();
      label();
      return;
    }
    if (frame) return;
    const tick = () => {
      const most = step(heat);
      heat *= held ? 1 : 0.97;
      draw();
      label();
      frame = held || (heat > 0.3 && most > 0.3) ? requestAnimationFrame(tick) : 0;
    };
    frame = requestAnimationFrame(tick);
  };

  let held = null;
  const moved = houses.filter((n) => kept[n.house]);
  if (moved.length > 0) {
    for (const n of moved) put(n, ...kept[n.house]);
    settle(false);
  }
  if (small) return;
  if (reset) reset.hidden = moved.length === 0;

  const place = (e) => new DOMPoint(e.clientX, e.clientY).matrixTransform(map.getScreenCTM().inverse());
  const of = (target) => nodes.find((n) => n.el === target.closest?.("[data-node]"));

  // A press that does not move opens the page of the faction, as a link does.
  let dragged = false;
  map.addEventListener("dragstart", (e) => e.preventDefault());
  map.addEventListener("pointerdown", (e) => {
    dragged = false;
    const node = of(e.target);
    if (e.button !== 0 || !node?.house) return;
    const from = place(e);
    held = { node, id: e.pointerId, dx: node.x - from.x, dy: node.y - from.y, x: e.clientX, y: e.clientY };
  });
  addEventListener("pointermove", (e) => {
    if (held?.id !== e.pointerId) return;
    if (!dragged) {
      if (Math.hypot(e.clientX - held.x, e.clientY - held.y) < 5) return;
      dragged = true;
      map.classList.add("moving");
    }
    const to = place(e);
    put(held.node, to.x + held.dx, to.y + held.dy);
    settle(true);
  });
  const release = (e) => {
    if (held?.id !== e.pointerId) return;
    const { node } = held;
    held = null;
    map.classList.remove("moving");
    if (!dragged) return;
    kept[node.house] = [Math.round(node.x), Math.round(node.y)];
    keep();
    settle(true);
  };
  addEventListener("pointerup", release);
  addEventListener("pointercancel", release);
  map.addEventListener("click", (e) => {
    if (dragged) e.preventDefault();
    dragged = false;
  });

  const ways = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
  map.addEventListener("keydown", (e) => {
    const node = of(e.target);
    if (!node?.house || !(e.key in ways) || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    const by = e.shiftKey ? 60 : 15;
    put(node, node.x + ways[e.key][0] * by, node.y + ways[e.key][1] * by);
    kept[node.house] = [Math.round(node.x), Math.round(node.y)];
    keep();
    settle(true);
  });

  reset?.addEventListener("click", () => {
    kept = {};
    keep();
    cancelAnimationFrame(frame);
    frame = 0;
    for (const n of nodes) [n.x, n.y] = [n.homeX, n.homeY];
    draw();
    label();
    // The button is gone, so the focus goes to what it changed.
    houses[0].el.focus({ preventScroll: true });
  });

  // Whoever is pointed at stands out with everything that is tied to them.
  const light = (node) => {
    map.classList.toggle("lit", Boolean(node));
    for (const n of nodes) n.el.classList.toggle("on", n === node);
    for (const l of lines) {
      const on = Boolean(node) && (l.a === node || l.b === node);
      l.el.classList.toggle("on", on);
      if (on) for (const n of [l.a, l.b]) n.el.classList.add("on");
    }
    for (const n of nodes) n.el.classList.toggle("self", n === node);
  };
  map.addEventListener("pointerover", (e) => held || e.pointerType !== "mouse" || light(of(e.target)));
  map.addEventListener("pointerleave", () => held || light(null));
  map.addEventListener("focusin", (e) => e.target.matches(":focus-visible") && light(of(e.target)));
  map.addEventListener("focusout", () => light(null));
})();

// Draws the ties between all names as sparks in space. The light is added up, so
// the more there is in a place, the hotter it looks. The page holds the
// same numbers without this script.
(() => {
  const screen = document.querySelector("[data-mesh]");
  const stage = screen?.querySelector("[data-stage]");
  const light = stage?.querySelector("[data-light]");
  const gl = light?.getContext("webgl2", { antialias: false, premultipliedAlpha: true });
  if (!gl) return;
  const layoutScript = new URL("mesh-layout.js" + new URL(document.currentScript.src).search, document.currentScript.src);
  const base = document.documentElement.dataset.base ?? "";
  const top = stage.querySelector("[data-names]");
  const pen = top.getContext("2d");
  const [says, card, still, grow] = ["says", "card", "still", "grow"].map((name) => stage.querySelector(`[data-${name}]`));
  const chips = [...stage.querySelectorAll("[data-spark]")];
  const calm = matchMedia("(prefers-reduced-motion: reduce)");
  const last = Number(screen.dataset.upto);
  stage.hidden = false;
  screen.classList.add("lit-up");

  const colours = chips.map((chip) => {
    const hex = getComputedStyle(chip).getPropertyValue("--spark").trim();
    return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
  });

  // What the drawing knows. Names and links are numbered as they are drawn.
  let every = { nodes: [], links: [] };
  let nodes = [];
  let links = [];
  let places = new Float32Array(0);
  let worker;
  let chosen = null;
  let pointed = null;
  let upto = last;
  let grown = 0; // when the growing began, or 0
  let turning = !calm.matches;
  let seen = true;
  const eye = { yaw: 0.6, pitch: 0.28, far: 900, reach: 500, x: 0, y: 0, z: 0, own: false };

  // Drawing
  const NEAR = 4;
  const common = `#version 300 es
precision highp float;
uniform mat3 turn; uniform vec3 at; uniform vec4 view; uniform vec4 lens; uniform float upto;
vec3 seen(vec3 p) { vec3 q = turn * (p - at); q.z += lens.x; return q; }
vec4 project(vec3 q) { return vec4(2. * (view.zw * q.z + q.xy * lens.y) / view.xy - q.z, q.z - ${2 * NEAR}., q.z) * vec4(1., -1., 1., 1.); }
float haze(float z) { return mix(1.25, .3, clamp((z - lens.x + lens.z) / (2. * lens.z), 0., 1.)); }
// What a chapter has just named burns brighter for a while.
float fresh(float first) { return 1. + 2.5 * max(0., 1. - (upto - first) / max(6., ${last}. * .035)) * lens.w; }`;
  const program = (vertex, fragment, fields, each) => {
    const p = gl.createProgram();
    for (const [type, text] of [[gl.VERTEX_SHADER, common + vertex], [gl.FRAGMENT_SHADER, "#version 300 es\nprecision highp float;" + fragment]]) {
      const shader = gl.createShader(type);
      gl.shaderSource(shader, text);
      gl.compileShader(shader);
      gl.attachShader(p, shader);
    }
    gl.linkProgram(p);
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error("mesh: " + gl.getProgramInfoLog(p));
    const vao = gl.createVertexArray();
    gl.bindVertexArray(vao);
    const buffers = fields.map((group) => {
      const buffer = gl.createBuffer();
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      const size = group.reduce((all, [, n]) => all + n, 0);
      let from = 0;
      for (const [name, n] of group) {
        const i = gl.getAttribLocation(p, name);
        gl.enableVertexAttribArray(i);
        gl.vertexAttribPointer(i, n, gl.FLOAT, false, size * 4, from * 4);
        gl.vertexAttribDivisor(i, each);
        from += n;
      }
      return buffer;
    });
    const uniforms = Object.fromEntries(["turn", "at", "view", "lens", "upto", "dense"].map((name) => [name, gl.getUniformLocation(p, name)]));
    return { p, vao, buffers, uniforms };
  };
  const threads = program(`
in vec3 a; in vec3 b; in vec3 tint; in vec3 other; in vec2 is; uniform vec2 dense; out vec3 c;
void main() {
  gl_Position = vec4(2., 2., 2., 1.);
  c = vec3(0.);
  if (is.y > upto) return;
  vec3 p = seen(a), q = seen(b);
  if (p.z < ${NEAR}. && q.z < ${NEAR}.) return;
  if (p.z < ${NEAR}.) p = mix(p, q, (${NEAR}. - p.z) / (q.z - p.z));
  if (q.z < ${NEAR}.) q = mix(q, p, (${NEAR}. - q.z) / (p.z - q.z));
  vec4 P = project(p), Q = project(q);
  vec2 d = (Q.xy / Q.w - P.xy / P.w) * view.xy;
  d = length(d) > 0. ? normalize(d) : vec2(1., 0.);
  bool end = (gl_VertexID & 1) == 1;
  vec4 o = end ? Q : P;
  o.xy += vec2(-d.y, d.x) * ((gl_VertexID & 2) == 2 ? 1. : -1.) * (is.x > 1. ? 1.7 : dense.y) / view.xy * o.w;
  gl_Position = o;
  c = (end ? other : tint) * dense.x * is.x * haze(end ? q.z : p.z) * (is.x > 1. ? 1. : fresh(is.y));
}`, `
in vec3 c; out vec4 o; void main() { o = vec4(c, 0.); }`,
  [[["a", 3], ["b", 3]], [["tint", 3], ["other", 3], ["is", 2]]], 1);
  const sparks = program(`
in vec3 a; in vec3 tint; in vec4 is; uniform vec2 dense; out vec3 c; out float hot; out float size;
void main() {
  gl_Position = vec4(2., 2., 2., 1.); gl_PointSize = 1.; c = vec3(0.); hot = 0.; size = 1.;
  if (is.y > upto) return;
  vec3 q = seen(a);
  if (q.z < ${NEAR}.) return;
  gl_Position = project(q);
  float r = max(is.x * lens.y / q.z, 1.1);
  size = min(r * 7., 220.) * dense.y;
  gl_PointSize = size;
  c = tint * is.z * min(1.15, haze(q.z)) * min(fresh(is.y), 2.2);
  hot = is.w;
}`, `
in vec3 c; in float hot; in float size; out vec4 o;
void main() {
  float d = length(gl_PointCoord * 2. - 1.);
  if (d > 1.) discard;
  float soft = 3. / size;
  float core = smoothstep(.29 + soft, .29 - soft, d);
  float halo = pow(1. - d, 3.) * .5;
  o = vec4(mix(c, vec3(1., .94, .82) * max(c.r, max(c.g, c.b)), hot * smoothstep(.34, .0, d)) * core + c * halo, core * .85 * min(1., length(c)));
}`, [[["a", 3]], [["tint", 3], ["is", 4]]], 0);

  const fill = (buffer, data) => {
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    gl.bufferData(gl.ARRAY_BUFFER, data, gl.DYNAMIC_DRAW);
  };
  const setPlaces = () => {
    const ends = new Float32Array(links.length * 6);
    links.forEach((l, i) => {
      for (let k = 0; k < 3; k++) {
        ends[i * 6 + k] = places[l.a.at * 3 + k];
        ends[i * 6 + 3 + k] = places[l.b.at * 3 + k];
      }
    });
    fill(threads.buffers[0], ends);
    fill(sparks.buffers[0], places);
  };
  // Whoever is pointed at or chosen stands out with everything tied to them.
  const setLook = () => {
    const who = pointed ?? chosen;
    const lines = new Float32Array(links.length * 8);
    links.forEach((l, i) => {
      const on = who && (l.a === who || l.b === who);
      lines.set([...colours[l.a.kind], ...colours[l.b.kind], on ? 1 + 1.6 / Math.sqrt(1 + who.ties.size / 40) : who ? 0.16 : 1, l.first], i * 8);
    });
    fill(threads.buffers[1], lines);
    const looks = new Float32Array(nodes.length * 7);
    nodes.forEach((n, i) => looks.set([...colours[n.kind], n.r, n.first, !who || n === who || who.ties.has(n) ? 1 : 0.12, n === who ? 1 : n.heat], i * 7));
    fill(sparks.buffers[1], looks);
  };

  // The middle of the drawing is right of the numbers, or below them.
  const box = () => ({ w: stage.clientWidth, h: stage.clientHeight });
  const middle = () => {
    const { w, h } = box();
    return w > 900 ? [w * 0.6, h * 0.47] : [w / 2, h * 0.46];
  };
  const focal = () => box().h * 1.15;
  const matrix = () => {
    const [a, b, c, d] = [Math.cos(eye.yaw), Math.sin(eye.yaw), Math.cos(eye.pitch), Math.sin(eye.pitch)];
    return [[a, 0, -b], [b * d, c, a * d], [b * c, -d, a * c]];
  };
  const project = (n, m, [mx, my], f) => {
    const i = n.at * 3;
    const [x, y, z] = [places[i] - eye.x, places[i + 1] - eye.y, places[i + 2] - eye.z];
    const depth = m[2][0] * x + m[2][1] * y + m[2][2] * z + eye.far;
    if (depth < NEAR) return null;
    const k = f / depth;
    return { x: mx + (m[0][0] * x + m[0][1] * y + m[0][2] * z) * k, y: my + (m[1][0] * x + m[1][1] * y + m[1][2] * z) * k, r: Math.max(n.r * k, 1.1), depth };
  };
  const frameAll = () => {
    if (eye.own || !nodes.length) return;
    const away = nodes.map((n) => Math.hypot(places[n.at * 3], places[n.at * 3 + 1], places[n.at * 3 + 2])).sort((a, b) => a - b);
    eye.reach = away[Math.floor((away.length - 1) * 0.95)] + 20;
    const { w, h } = box();
    const free = Math.min(w > 900 ? w * 0.42 : w * 0.55, h * 0.5);
    eye.far = Math.hypot(eye.reach, (eye.reach * focal()) / free);
  };

  const draw = (now) => {
    const { w, h } = box();
    const dots = Math.min(devicePixelRatio || 1, 2);
    for (const canvas of [light, top]) {
      const [cw, ch] = [Math.round(w * dots), Math.round(h * dots)];
      if (canvas.width !== cw || canvas.height !== ch) [canvas.width, canvas.height] = [cw, ch];
    }
    const [m, at, f] = [matrix(), middle(), focal()];
    gl.viewport(0, 0, light.width, light.height);
    gl.clearColor(0, 0, 0, 0);
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.enable(gl.BLEND);
    gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA);
    const chapter = grown ? upto : last;
    const use = ({ p, vao, uniforms: u }, dense) => {
      gl.useProgram(p);
      gl.bindVertexArray(vao);
      gl.uniformMatrix3fv(u.turn, true, m.flat());
      gl.uniform3f(u.at, eye.x, eye.y, eye.z);
      gl.uniform4f(u.view, w, h, at[0], at[1]);
      gl.uniform4f(u.lens, eye.far, f, eye.reach, grown ? 1 : 0);
      gl.uniform1f(u.upto, chapter);
      gl.uniform2f(u.dense, ...dense);
    };
    use(threads, [Math.min(0.4, 7 / Math.sqrt(links.length + 1)), dots > 1 ? 0.7 : 1]);
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, 4, links.length);
    use(sparks, [1, dots]);
    gl.drawArrays(gl.POINTS, 0, nodes.length);
    write(m, at, f, dots, chapter);
  };

  // Writes the names that have room, those with the most ties first.
  const write = (m, at, f, dots, chapter) => {
    const { w, h } = box();
    pen.setTransform(dots, 0, 0, dots, 0, 0);
    pen.clearRect(0, 0, w, h);
    const who = pointed ?? chosen;
    const small = w <= 900;
    const taken = [...stage.parentElement.querySelectorAll("[data-counts], .mesh-tools, [data-card]:not([hidden])")].map((el) => {
      const [a, b] = [el.getBoundingClientRect(), stage.getBoundingClientRect()];
      return [a.left - b.left, a.top - b.top, a.right - b.left, a.bottom - b.top];
    });
    const list = who ? [who, ...[...who.ties.keys()].sort((a, b) => b.ties.size - a.ties.size)] : nodes;
    let left = who ? 40 : small ? 10 : 26;
    pen.textAlign = "center";
    pen.lineJoin = "round";
    pen.strokeStyle = "#0c0908";
    for (const n of list.slice(0, 220)) {
      if (!left) break;
      if (n.first > chapter) continue;
      const s = project(n, m, at, f);
      if (!s || s.x < 0 || s.x > w || s.y < 0 || s.y > h) continue;
      const size = n === who ? 19 : Math.round(Math.min(18, Math.max(13, 10 + s.r * 0.7)));
      pen.font = `600 ${size}px Saira, system-ui, sans-serif`;
      const text = [...n.name].length > 26 ? [...n.name].slice(0, 25).join("").trim() + "…" : n.name;
      const half = pen.measureText(text).width / 2 + 5;
      const y = s.y + s.r + size + 1;
      const area = [s.x - half, y - size, s.x + half, y + 5];
      if (area[0] < 4 || area[2] > w - 4 || (n !== who && taken.some((t) => area[0] < t[2] && t[0] < area[2] && area[1] < t[3] && t[1] < area[3]))) continue;
      taken.push(area);
      left--;
      pen.globalAlpha = n === who ? 1 : Math.min(1, Math.max(0.5, 1.05 - (s.depth - eye.far + eye.reach) / (3.4 * eye.reach)));
      pen.lineWidth = 4;
      pen.strokeText(text, s.x, y);
      pen.fillStyle = n === who ? "#ffe3b3" : "#f1e8dc";
      pen.fillText(text, s.x, y);
    }
    pen.globalAlpha = 1;
  };

  // Frames are only drawn while something moves.
  let frame = 0;
  let before = 0;
  const kick = () => (frame ||= requestAnimationFrame(tick));
  const tick = (now) => {
    frame = 0;
    if (!seen || document.hidden) return (before = 0);
    const passed = before ? Math.min(now - before, 50) : 0;
    const turns = turning && !pointed && !held.size && nodes.length > 0;
    if (turns) eye.yaw += passed * 0.00009;
    if (grown) {
      upto = Math.max(1, ((now - grown) / 14000) * last);
      says.textContent = `Chapter ${Math.min(last, Math.round(upto))}`;
      if (upto > last * 1.05) [grown, upto, says.textContent, grow.textContent] = [0, last, "", "Watch it grow"];
    }
    draw(now);
    before = turns || grown ? now : 0;
    if (turns || grown) kick();
  };

  // Shows the kinds that are pressed and lets them find their places.
  const arrange = () => {
    const on = chips.map((chip) => chip.getAttribute("aria-pressed") === "true");
    links = every.links.filter((l) => on[l.a.kind] && on[l.b.kind]);
    for (const n of every.nodes) n.ties = new Map();
    for (const l of links) {
      l.a.ties.set(l.b, l.count);
      l.b.ties.set(l.a, l.count);
    }
    const was = places;
    nodes = every.nodes.filter((n) => n.ties.size > 0).sort((a, b) => b.ties.size - a.ties.size);
    const next = new Float32Array(nodes.length * 3);
    // A few sparks have the room to be larger.
    const large = 1 + 1.4 / (1 + nodes.length / 400);
    nodes.forEach((n, i) => {
      if (n.at !== undefined) next.set(was.subarray(n.at * 3, n.at * 3 + 3), i * 3);
      else {
        // Even steps over a ball, the most tied in the middle.
        const [far, height, around] = [22 * Math.cbrt(i + 1), 1 - 2 * ((i * 0.618034) % 1), i * 2.39996];
        const wide = Math.sqrt(1 - height * height);
        next.set([far * wide * Math.cos(around), far * height, far * wide * Math.sin(around)], i * 3);
      }
      n.r = Math.min(20, (2.1 + Math.sqrt(n.ties.size) * 0.75) * large);
      n.heat = Math.min(1, 0.15 + n.ties.size / 60);
    });
    for (const n of every.nodes) n.at = undefined;
    nodes.forEach((n, i) => (n.at = i));
    places = next;
    if (chosen && chosen.at === undefined) choose(null);
    pointed = null;
    setPlaces();
    setLook();
    frameAll();
    kick();

    worker?.terminate();
    if (!nodes.length) {
      says.textContent = "Nothing of these is tied to anything.";
      return;
    }
    says.textContent = "Finding their places…";
    worker = new Worker(layoutScript);
    stage.classList.toggle("settling", calm.matches);
    worker.onmessage = ({ data }) => {
      if (calm.matches && !data.done) return;
      places = data.places;
      setPlaces();
      frameAll();
      if (data.done) {
        if (!grown) says.textContent = "";
        stage.classList.remove("settling");
        stage.dataset.settled = "";
      }
      kick();
    };
    worker.onerror = () => {
      says.textContent = "";
      stage.classList.remove("settling");
    };
    delete stage.dataset.settled;
    worker.postMessage({ count: nodes.length, links: Uint32Array.from(links.flatMap((l) => [l.a.at, l.b.at])), places: Float64Array.from(places) });
  };

  // The window about the chosen one
  const make = (tag, text, more) => Object.assign(document.createElement(tag), { textContent: text }, more);
  const choose = (n) => {
    chosen = n;
    card.hidden = !n;
    setLook();
    kick();
    if (!n) return;
    const page = (o) => `${base}/${last}/entities/${o.id}`;
    const head = make("h2", "");
    head.append(make("a", n.name, { href: page(n) }));
    const near = [...n.ties].sort(([a, x], [b, y]) => y - x || b.ties.size - a.ties.size);
    const list = make("ul", "");
    for (const [o, count] of near.slice(0, 8)) {
      const row = make("button", o.name, { type: "button", className: "spark-" + chips[o.kind].className.replace("spark-", "") });
      row.append(make("small", count + "×", { title: `${count} statements` }));
      row.addEventListener("click", () => choose(o));
      const item = make("li", "");
      item.append(row);
      list.append(item);
    }
    const shut = make("button", "Close", { type: "button", className: "shut" });
    shut.addEventListener("click", () => {
      choose(null);
      top.focus({ preventScroll: true });
    });
    const ways = make("p", "", { className: "ways" });
    ways.append(make("a", "All about it", { href: page(n), className: "btn btn-gold" }), shut);
    card.replaceChildren(head, make("p", `Tied to ${n.ties.size.toLocaleString("en")}, first in ch. ${n.first}`, { className: "soft" }), list, ways);
  };

  // Pointer, wheel and keys
  const held = new Map();
  let moved = false;
  let spread = 0;
  const under = (e) => {
    const edge = top.getBoundingClientRect();
    const [x, y] = [e.clientX - edge.left, e.clientY - edge.top];
    const [m, at, f] = [matrix(), middle(), focal()];
    let best = null;
    let least = Infinity;
    for (const n of nodes) {
      if (n.first > upto) continue;
      const s = project(n, m, at, f);
      if (!s) continue;
      const off = Math.hypot(s.x - x, s.y - y) - s.r;
      if (off < (e.pointerType === "touch" ? 16 : 7) && Math.max(off, 0) * 1000 + s.depth < least) [best, least] = [n, Math.max(off, 0) * 1000 + s.depth];
    }
    return best;
  };
  const point = (n) => {
    if (n === pointed) return;
    pointed = n;
    top.classList.toggle("on-one", Boolean(n));
    setLook();
    kick();
  };
  const zoom = (by) => {
    eye.own = true;
    eye.far = Math.min(Math.max(eye.far * by, 40), eye.reach * 12);
    kick();
  };
  const turn = (dx, dy) => {
    eye.yaw -= dx;
    eye.pitch = Math.min(1.5, Math.max(-1.5, eye.pitch + dy));
    kick();
  };
  top.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    held.set(e.pointerId, [e.clientX, e.clientY]);
    moved = held.size > 1;
    spread = 0;
    top.setPointerCapture(e.pointerId);
  });
  top.addEventListener("pointermove", (e) => {
    const from = held.get(e.pointerId);
    if (!from) return e.pointerType === "mouse" && point(under(e));
    const [dx, dy] = [e.clientX - from[0], e.clientY - from[1]];
    if (!moved && Math.hypot(dx, dy) < 5) return;
    moved = true;
    point(null);
    held.set(e.pointerId, [e.clientX, e.clientY]);
    if (held.size > 1) {
      const [a, b] = [...held.values()];
      const now = Math.hypot(a[0] - b[0], a[1] - b[1]);
      if (spread) zoom(spread / Math.max(now, 1));
      spread = now;
    } else turn(dx * 0.005, dy * 0.005);
  });
  const release = (e) => {
    if (!held.delete(e.pointerId)) return;
    if (!moved && e.type === "pointerup") choose(under(e));
    kick();
  };
  top.addEventListener("pointerup", release);
  top.addEventListener("pointercancel", release);
  top.addEventListener("pointerleave", () => held.size || point(null));
  // The wheel alone scrolls the page.
  top.addEventListener("wheel", (e) => {
    if (!e.ctrlKey && !e.metaKey) return;
    e.preventDefault();
    zoom(Math.exp(e.deltaY * 0.006));
  }, { passive: false });
  top.addEventListener("keydown", (e) => {
    if (e.altKey || e.ctrlKey || e.metaKey) return;
    const ways = { ArrowLeft: [0.12, 0], ArrowRight: [-0.12, 0], ArrowUp: [0, 0.12], ArrowDown: [0, -0.12] };
    if (ways[e.key]) turn(...ways[e.key]);
    else if (e.key === "+" || e.key === "=") zoom(0.85);
    else if (e.key === "-") zoom(1.18);
    else if (e.key === "Escape") choose(null);
    else return;
    e.preventDefault();
    e.stopPropagation();
  });

  for (const chip of chips) {
    chip.addEventListener("click", () => {
      chip.setAttribute("aria-pressed", String(chip.getAttribute("aria-pressed") !== "true"));
      arrange();
    });
  }
  for (const button of stage.querySelectorAll("[data-zoom]")) button.addEventListener("click", () => zoom(Number(button.dataset.zoom)));
  const sayStill = () => (still.textContent = turning ? "Hold still" : "Let it turn");
  still.addEventListener("click", () => {
    turning = !turning;
    sayStill();
    kick();
  });
  sayStill();
  grow.addEventListener("click", () => {
    if (grown) [grown, upto, says.textContent, grow.textContent] = [0, last, "", "Watch it grow"];
    else [grown, grow.textContent] = [performance.now(), "Show all of it"];
    choose(null);
  });

  new IntersectionObserver(([entry]) => {
    seen = entry.isIntersecting;
    if (seen) kick();
  }).observe(stage);
  document.addEventListener("visibilitychange", kick);
  new ResizeObserver(() => {
    frameAll();
    kick();
  }).observe(stage);
  document.fonts.load("600 16px Saira").then(kick, () => {});

  fetch(base + screen.dataset.mesh)
    .then((answer) => (answer.ok ? answer.json() : Promise.reject(new Error(answer.statusText))))
    .then((all) => {
      every.nodes = all.nodes.map(([id, name, kind, first]) => ({ id, name, kind, first, ties: new Map() }));
      every.links = all.links.map(([a, b, count, first]) => ({ a: every.nodes[a], b: every.nodes[b], count, first }));
      // Kinds without a spark have nothing to switch.
      chips.forEach((chip, i) => (chip.hidden = !every.nodes.some((n) => n.kind === i)));
      arrange();
    })
    .catch(() => (says.textContent = "The ties could not be loaded. Reload the page to try again."));
})();

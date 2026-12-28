// Finds places in space for the names that mesh.js draws. Every two push each
// other away and every tie pulls, and the pushing of those far off is taken
// together (Barnes and Hut). It runs beside the page, so that the page stays
// quick, and sends the places as they get better.
onmessage = ({ data: { count, links, places } }) => {
  const p = places;
  const v = new Float64Array(count * 3);
  const degree = new Uint32Array(count);
  for (const n of links) degree[n]++;

  // The cells of the tree: eight children each, the sum of the places in them
  // and how many there are. A leaf knows its only name.
  const room = count * 12 + 64;
  const child = new Int32Array(room * 8);
  const sum = new Float64Array(room * 3);
  const held = new Uint32Array(room);
  const leaf = new Int32Array(room);
  const width = new Float64Array(room);
  const corner = new Float64Array(room * 3);
  let cells = 0;
  const cell = (x, y, z, w) => {
    const c = cells++;
    child.fill(0, c * 8, c * 8 + 8);
    sum.fill(0, c * 3, c * 3 + 3);
    [held[c], leaf[c], width[c]] = [0, -1, w];
    [corner[c * 3], corner[c * 3 + 1], corner[c * 3 + 2]] = [x, y, z];
    return c;
  };
  const inner = (c, n) => {
    const half = width[c] / 2;
    const [x, y, z] = [corner[c * 3], corner[c * 3 + 1], corner[c * 3 + 2]];
    const [a, b, d] = [p[n * 3] >= x + half ? 1 : 0, p[n * 3 + 1] >= y + half ? 1 : 0, p[n * 3 + 2] >= z + half ? 1 : 0];
    const at = c * 8 + a + 2 * b + 4 * d;
    return (child[at] ||= cell(x + a * half, y + b * half, z + d * half, half));
  };
  const hold = (c, n) => {
    held[c]++;
    for (let k = 0; k < 3; k++) sum[c * 3 + k] += p[n * 3 + k];
  };
  const plant = () => {
    let [low, high] = [Infinity, -Infinity];
    for (const x of p) [low, high] = [Math.min(low, x), Math.max(high, x)];
    cells = 0;
    cell(low, low, low, high - low + 1);
    for (let n = 0; n < count; n++) {
      let c = 0;
      for (let depth = 0; ; depth++) {
        hold(c, n);
        if (held[c] === 1) {
          leaf[c] = n;
          break;
        }
        if (depth > 22 || cells > room - 4) {
          leaf[c] = -1;
          break;
        }
        if (leaf[c] >= 0) {
          const other = leaf[c];
          leaf[c] = -1;
          const to = inner(c, other);
          hold(to, other);
          leaf[to] = other;
        }
        c = inner(c, n);
      }
    }
  };

  const stack = new Int32Array(512);
  const step = (heat) => {
    plant();
    for (let n = 0; n < count; n++) {
      const [x, y, z] = [p[n * 3], p[n * 3 + 1], p[n * 3 + 2]];
      let [fx, fy, fz] = [-x * 0.035, -y * 0.035, -z * 0.035];
      let top = 0;
      stack[top++] = 0;
      while (top) {
        const c = stack[--top];
        if (leaf[c] === n) continue;
        const m = held[c];
        let [dx, dy, dz] = [x - sum[c * 3] / m, y - sum[c * 3 + 1] / m, z - sum[c * 3 + 2] / m];
        let d = dx * dx + dy * dy + dz * dz;
        if (leaf[c] < 0 && width[c] * width[c] > 0.9 * d) {
          let parted = false;
          for (let k = c * 8; k < c * 8 + 8; k++) {
            if (!child[k]) continue;
            stack[top++] = child[k];
            parted = true;
          }
          if (parted) continue;
        }
        if (d < 1) [dx, dy, dz, d] = [Math.random() - 0.5, Math.random() - 0.5, Math.random() - 0.5, 1];
        const f = (300 * m) / Math.max(d, 60);
        fx += dx * f;
        fy += dy * f;
        fz += dz * f;
      }
      v[n * 3] += fx * heat;
      v[n * 3 + 1] += fy * heat;
      v[n * 3 + 2] += fz * heat;
    }
    for (let i = 0; i < links.length; i += 2) {
      const [a, b] = [links[i] * 3, links[i + 1] * 3];
      const [dx, dy, dz] = [p[b] - p[a], p[b + 1] - p[a + 1], p[b + 2] - p[a + 2]];
      const [da, db] = [degree[links[i]], degree[links[i + 1]]];
      const d = Math.sqrt(dx * dx + dy * dy + dz * dz) || 1;
      const f = (((d - 55) / d) * 0.6 * heat) / Math.min(da, db);
      // The one with fewer ties moves more.
      const share = da / (da + db);
      for (const [k, way] of [[0, dx], [1, dy], [2, dz]]) {
        v[b + k] -= way * f * share;
        v[a + k] += way * f * (1 - share);
      }
    }
    for (let i = 0; i < p.length; i++) p[i] += v[i] *= 0.6;
  };

  let sent = 0;
  for (let heat = 1; heat > 0.012; heat *= 0.98) {
    step(heat);
    if (performance.now() - sent < 40) continue;
    postMessage({ places: Float32Array.from(p) });
    sent = performance.now();
  }
  postMessage({ places: Float32Array.from(p), done: true });
};

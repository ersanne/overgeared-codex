// The service worker of the site. It answers every request below its scope
// with the program in codex.wasm, which holds the pages of the companion.
const version = "{{.Version}}";
const program = "{{.Program}}";
const base = new URL(registration.scope).pathname.replace(/\/$/, "");
// The files that the host answers for itself: the script that keeps this worker
// awake, and what search engines and previews of links read.
const hosted = ["awake.js", "robots.txt", "sitemap.xml", "card.png"];
importScripts("wasm_exec.js");

// The files of this version are kept, so that the site works offline once
// they were loaded. Their names do not change, so a new version loads its own.
const files = "codex-" + version;
const settings = "reader";
const load = async (name) => {
  const cache = await caches.open(files);
  const address = `${base}/data/${name}`;
  let found = await cache.match(address);
  if (!found) {
    found = await fetch(`${address}?v=${version}`);
    if (!found.ok) throw new Error(`${name}: status ${found.status}`);
    await cache.put(address, found.clone());
  }
  return new Uint8Array(await found.arrayBuffer());
};

const call = (name, ...args) => {
  const answer = self.codex[name](...args);
  if (answer.error) throw new Error(answer.error);
  return answer.value;
};

// Browsers stop a worker that has nothing to do, and start it again with the
// next request.
let started;
const start = async () => {
  const go = new Go();
  let code = await load(program);
  if (code[0] === 0x1f && code[1] === 0x8b) {
    code = await new Response(new Blob([code]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer();
  }
  const [{ instance }, index] = await Promise.all([WebAssembly.instantiate(code, go.importObject), load("index.json.gz")]);
  go.run(instance);
  call("open", index, base);
};
const ready = () => (started ??= start().catch((err) => {
  started = undefined;
  throw err;
}));

// What is kept about the reader: the bookmark and whom the timeline follows.
const recall = async (name) => {
  const kept = await (await caches.open(settings)).match(`${base}/${name}`);
  return kept ? kept.text() : "";
};
const keep = async (name, value) => (await caches.open(settings)).put(`${base}/${name}`, new Response(String(value)));

// Parts are loaded one after the other, whoever asks for them.
let parts = Promise.resolve();
const loadParts = (bookmark) => (parts = parts.catch(() => {}).then(async () => {
  const missing = call("missing", bookmark);
  const contents = await Promise.all(missing.map(load));
  missing.forEach((name, i) => call("load", name, contents[i]));
}));

const answer = async (request) => {
  await ready();
  const bookmark = Number(await recall("bookmark"));
  const follow = await recall("follow");
  if (bookmark) await loadParts(bookmark);
  const url = new URL(request.url);
  const post = request.method === "POST";
  const page = call("get", url.pathname + url.search, post, post ? await request.text() : "", bookmark, follow);
  if (page.bookmark !== bookmark) await keep("bookmark", page.bookmark);
  if (page.follow !== follow) await keep("follow", page.follow);
  if (page.header.Location) return Response.redirect(new URL(page.header.Location, url), page.status);
  return new Response(page.body, { status: page.status, headers: page.header });
};

const failed = (err) => new Response(`The codex could not be loaded: ${err.message}\nReload the page to try again.`, { status: 503, headers: { "Content-Type": "text/plain; charset=utf-8" } });

addEventListener("install", (e) => {
  skipWaiting();
  e.waitUntil(Promise.all([load(program), load("index.json.gz")]));
});
addEventListener("activate", (e) => e.waitUntil((async () => {
  for (const name of await caches.keys()) {
    if (name.startsWith("codex-") && name !== files) await caches.delete(name);
  }
  await clients.claim();
})()));
addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== location.origin || !url.pathname.startsWith(base + "/")) return;
  if (hosted.some((name) => url.pathname === `${base}/${name}`)) return;
  e.respondWith(answer(e.request).catch(failed));
});
// awake.js asks for this while a page is in view.
addEventListener("message", (e) => e.waitUntil(ready()));

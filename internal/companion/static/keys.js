// The keys of the codex: a number opens a section, and the arrow keys walk
// through a list whose entries show beside it. lookup.js takes the slash.
(() => {
  const free = (e) => !(e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) && !e.target.closest("input, textarea, select, [contenteditable], [role=slider], [popover], .house");
  addEventListener("keydown", (e) => {
    if (!free(e)) return;
    if (/^[1-6]$/.test(e.key)) document.querySelectorAll(".menu > a")[e.key - 1]?.click();
  });

  // A row of a list shows what it names beside the list, without a new page.
  const board = document.querySelector("[data-board]");
  if (!board) return;
  let asking;
  const show = async (row, remember) => {
    asking?.abort();
    const own = (asking = new AbortController());
    mark(row);
    const pane = board.querySelector("[data-pane]");
    pane.setAttribute("aria-busy", "true");
    board.classList.add("opened");
    try {
      const answer = await fetch(row.href, { signal: own.signal });
      if (!answer.ok) throw new Error(`status ${answer.status}`);
      const page = new DOMParser().parseFromString(await answer.text(), "text/html");
      const fresh = page.querySelector("[data-pane]");
      if (own.signal.aborted) return;
      if (!fresh) throw new Error("nothing to show");
      pane.replaceWith(fresh);
      const at = new URL(row.href);
      if (remember) history.replaceState(history.state, "", at);
      // The controls that come back to this page come back to this row.
      const path = at.pathname.slice((document.documentElement.dataset.base ?? "").length).replace(/^\/\d+/, "") + at.search;
      for (const input of document.querySelectorAll('input[name="page"]')) input.value = path;
      const timeline = document.querySelector(".timeline");
      if (timeline) timeline.dataset.page = path;
    } catch (e) {
      if (e.name !== "AbortError") location.assign(row.href);
    }
  };
  const rows = () => [...board.querySelectorAll("a[data-row]")].filter((row) => !row.hidden && !row.closest("details:not([open])"));
  const mark = (row) => {
    for (const other of board.querySelectorAll("a[data-row][aria-current]")) other.removeAttribute("aria-current");
    row.setAttribute("aria-current", "true");
  };
  board.addEventListener("click", (e) => {
    if (e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const row = e.target.closest("a[data-row]");
    if (row) {
      e.preventDefault();
      // A second press opens the page itself.
      if (row.hasAttribute("aria-current") && board.classList.contains("opened") && e.detail > 1) return location.assign(board.querySelector("[data-page]").href);
      show(row, true);
      return;
    }
    if (e.target.closest("[data-shut]")) {
      e.preventDefault();
      board.classList.remove("opened");
      history.replaceState(history.state, "", e.target.closest("[data-shut]").href);
    }
  });
  addEventListener("keydown", (e) => {
    if (e.key === "Escape" && board.classList.contains("opened")) return board.querySelector("[data-shut]")?.click();
    // In a tree the arrows to the sides fold what lies in the chosen row.
    if (free(e) && (e.key === "ArrowRight" || e.key === "ArrowLeft")) {
      const fold = board.querySelector("a[data-row][aria-current]")?.closest("[data-nest]")?.querySelector(":scope > details");
      if (fold) {
        e.preventDefault();
        fold.open = e.key === "ArrowRight";
      }
      return;
    }
    if (!free(e) || (e.key !== "ArrowDown" && e.key !== "ArrowUp")) return;
    const all = rows();
    const at = all.findIndex((row) => row.hasAttribute("aria-current"));
    const next = all[at + (e.key === "ArrowDown" ? 1 : -1)];
    if (!next) return;
    e.preventDefault();
    next.focus({ preventScroll: true });
    next.scrollIntoView({ block: "nearest" });
    show(next, true);
  });
  board.querySelector("a[data-row][aria-current]")?.scrollIntoView({ block: "nearest" });

  // The field above the list narrows it while a name is typed. The rows that the
  // page left out are asked for once.
  const field = board.querySelector("[data-narrow]");
  if (!field) return;
  const plain = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").replace(/[‘’]/g, "'").toLowerCase();
  let whole;
  const all = () => (whole ??= (async () => {
    const more = board.querySelector("[data-more]");
    if (!more) return;
    const page = new DOMParser().parseFromString(await (await fetch(more.href)).text(), "text/html");
    const now = board.querySelector("a[data-row][aria-current]")?.dataset.row;
    board.querySelector("[data-rows]").replaceWith(page.querySelector("[data-rows]"));
    const row = board.querySelector(`a[data-row="${now}"]`);
    if (row) mark(row);
  })());
  field.hidden = false;
  // While the list is narrowed a tree is open, and folds back afterwards.
  let folded;
  field.addEventListener("input", async () => {
    await all().catch(() => (whole = undefined));
    const words = plain(field.value).split(/\s+/).filter(Boolean);
    let left = 0;
    for (const row of board.querySelectorAll("a[data-row]")) {
      const text = plain(row.textContent);
      row.hidden = !words.every((w) => text.includes(w));
      if (!row.hidden) left++;
    }
    const folds = [...board.querySelectorAll("[data-nest] > details")];
    if (words.length) {
      folded ??= folds.filter((fold) => !fold.open);
      for (const fold of folds) fold.open = true;
    } else if (folded) {
      for (const fold of folded) fold.open = false;
      folded = undefined;
    }
    // What a row that fits lies in stays, to say where it is.
    for (const nest of board.querySelectorAll("[data-nest]:has(a[data-row]:not([hidden]))")) nest.querySelector("a[data-row]").hidden = false;
    board.querySelector("[data-left]").textContent = left;
    board.querySelector("[data-nothing]").hidden = left > 0;
  });
})();

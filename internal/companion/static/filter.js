// Answers a search in the index while it is typed: the page asks for the rows
// that match and puts them in place of what it shows. Without this script the
// form asks for a page of its own.
(() => {
  const filter = document.getElementById("filter");
  if (!filter) return;
  const search = document.getElementById("search");
  const submit = filter.querySelector(".submit");
  const chips = filter.querySelector(".chips");
  // The server says which kind the address asks for.
  let kind = submit.value;
  let asking;

  const address = () => {
    const url = new URL(filter.action);
    for (const [key, value] of [["q", search.value.trim()], ["kind", kind]]) if (value) url.searchParams.set(key, value);
    return url;
  };
  // The address keeps the search, so that a reload and the other controls of
  // the page return to it.
  const remember = (url) => {
    history.replaceState(history.state, "", url);
    const page = "/entities" + url.search;
    for (const input of document.querySelectorAll('input[name="page"]')) input.value = page;
    const timeline = document.querySelector(".timeline");
    if (timeline) timeline.dataset.page = page;
    submit.value = kind;
  };
  const show = async () => {
    asking?.abort();
    const own = (asking = new AbortController());
    const url = address();
    remember(url);
    const rows = new URL(url);
    rows.searchParams.set("rows", "1");
    try {
      const answer = await fetch(rows, { signal: own.signal });
      if (!answer.ok) throw new Error(`status ${answer.status}`);
      const page = new DOMParser().parseFromString(await answer.text(), "text/html");
      if (own.signal.aborted) return;
      document.getElementById("results").replaceWith(page.getElementById("results"));
      filter.querySelector(".found").textContent = page.querySelector("#filter .found").textContent;
      const now = page.querySelector("#filter .chips");
      // The buttons stay, so that the focus does.
      [...chips.children].forEach((chip, i) => {
        const fresh = now.children[i];
        for (const name of ["aria-pressed", "class"]) {
          if (fresh.hasAttribute(name)) chip.setAttribute(name, fresh.getAttribute(name));
          else chip.removeAttribute(name);
        }
        chip.replaceChildren(...fresh.childNodes);
      });
      chips.hidden = now.hidden;
    } catch (e) {
      if (e.name !== "AbortError") location.assign(url);
    }
  };

  chips.addEventListener("click", (e) => {
    const chip = e.target.closest("button");
    if (!chip) return;
    e.preventDefault();
    kind = chip.dataset.kind;
    show();
  });
  let pause;
  search.addEventListener("input", () => {
    clearTimeout(pause);
    pause = setTimeout(show, 120);
  });
  // The button is for pages without scripts. The Enter key still asks the
  // server, which leads to the page of a name that only one entity has.
  filter.classList.add("live");
  // Where a keyboard is likely, typing can start at once.
  if (matchMedia("(pointer: fine)").matches && !location.hash) search.focus({ preventScroll: true });
})();

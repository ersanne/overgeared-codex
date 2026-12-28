// Suggests entities while a name is typed, from those of the chapter the page
// shows, and lets "/" reach the field.
(() => {
  document.documentElement.classList.add("js");
  const form = document.querySelector("form.lookup");
  if (!form) return;
  const input = form.querySelector("input[name=q]");
  const upto = form.dataset.upto;
  const list = Object.assign(document.createElement("ul"), { id: "matches", className: "matches", hidden: true });
  list.setAttribute("role", "listbox");
  list.setAttribute("aria-label", "Matching names");
  form.append(list);
  for (const [name, value] of Object.entries({ role: "combobox", "aria-expanded": "false", "aria-controls": list.id, "aria-autocomplete": "list" })) {
    input.setAttribute(name, value);
  }

  // Case, quotes and accents do not matter to a search.
  const plain = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").replace(/[‘’]/g, "'").toLowerCase();
  const base = document.documentElement.dataset.base ?? ""; // set where the site is not at the root of its host
  let index;
  let selected = -1;
  const load = () => (index ??= fetch(`${base}/${upto}/index.json`).then((r) => (r.ok ? r.json() : Promise.reject(r.status))));

  const close = () => {
    list.hidden = true;
    selected = -1;
    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
  };
  const select = (i) => {
    const options = [...list.querySelectorAll("[role=option]")];
    if (!options.length) return;
    selected = (i + options.length) % options.length;
    options.forEach((o, n) => o.setAttribute("aria-selected", String(n === selected)));
    input.setAttribute("aria-activedescendant", options[selected].id);
    options[selected].scrollIntoView({ block: "nearest" });
  };
  const open = (entry) => location.assign(`${base}/${upto}/entities/${entry}`);
  const line = (className, text) => Object.assign(document.createElement("span"), { className, textContent: text });

  const show = async () => {
    const typed = input.value;
    const words = plain(typed).split(/\s+/).filter(Boolean);
    if (!words.length) return close();
    let entries;
    try {
      entries = await load();
    } catch {
      index = undefined; // try again with the next letter
      return close();
    }
    if (typed !== input.value) return;
    const found = entries.filter((e) => {
      const all = plain([e.name, ...e.aliases].join("|"));
      return words.every((w) => all.includes(w));
    }).slice(0, 8);
    selected = -1;
    input.removeAttribute("aria-activedescendant");
    list.replaceChildren(...found.map((e, i) => {
      const option = Object.assign(document.createElement("li"), { id: "match-" + i });
      option.setAttribute("role", "option");
      option.setAttribute("aria-selected", "false");
      option.dataset.id = e.id;
      option.append(line("match-name", e.name), line("match-kind", e.kind));
      // The other names that the words were found in.
      const aliases = e.aliases.filter((a) => words.some((w) => plain(a).includes(w) && !plain(e.name).includes(w)));
      if (aliases.length) option.append(line("match-alias", "also " + aliases.join(", ")));
      return option;
    }));
    if (!found.length) list.append(Object.assign(document.createElement("li"), { className: "none", textContent: "No name matches." }));
    list.hidden = false;
    input.setAttribute("aria-expanded", "true");
  };

  input.addEventListener("input", show);
  input.addEventListener("focus", show);
  input.addEventListener("blur", close);
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      if (list.hidden) show();
      else select(e.key === "ArrowDown" ? selected + 1 : (selected < 0 ? -1 : selected - 1));
    } else if (e.key === "Escape" && !list.hidden) {
      e.preventDefault();
      close();
    } else if (e.key === "Enter" && selected >= 0) {
      e.preventDefault();
      open(list.children[selected].dataset.id);
    }
  });
  // Pressing on the list must not take the focus from the field.
  list.addEventListener("pointerdown", (e) => e.preventDefault());
  list.addEventListener("click", (e) => {
    const option = e.target.closest("[role=option]");
    if (option) open(option.dataset.id);
  });

  addEventListener("keydown", (e) => {
    if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || e.target.closest("input, textarea, select, [contenteditable]")) return;
    e.preventDefault();
    input.focus();
    input.select();
  });
})();

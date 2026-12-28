// Suggests entities in the two fields of the comparison, as the lookup does,
// and compares once both are named.
(() => {
  const form = document.querySelector("form.duel-picker");
  if (!form) return;
  const upto = form.dataset.upto;
  const fields = [...form.querySelectorAll("input[type=text]")];
  // Case, quotes and accents do not matter to a search.
  const plain = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").replace(/[‘’]/g, "'").toLowerCase().trim();
  const base = document.documentElement.dataset.base ?? ""; // set where the site is not at the root of its host
  let index;
  const load = () => (index ??= fetch(`${base}/${upto}/index.json`).then((r) => (r.ok ? r.json() : Promise.reject(r.status))));
  const line = (className, text) => Object.assign(document.createElement("span"), { className, textContent: text });

  for (const input of fields) {
    const side = input.name[0];
    const list = Object.assign(document.createElement("ul"), { id: `${input.id}-matches`, className: "matches", hidden: true });
    list.setAttribute("role", "listbox");
    list.setAttribute("aria-label", "Matching names");
    input.parentElement.append(list);
    input.removeAttribute("list");
    for (const [name, value] of Object.entries({ role: "combobox", "aria-expanded": "false", "aria-controls": list.id, "aria-autocomplete": "list" })) {
      input.setAttribute(name, value);
    }
    let found = [];
    let selected = -1;

    const close = () => {
      list.hidden = true;
      selected = -1;
      input.setAttribute("aria-expanded", "false");
      input.removeAttribute("aria-activedescendant");
    };
    const select = (i) => {
      if (!found.length) return;
      selected = (i + found.length) % found.length;
      [...list.children].forEach((o, n) => o.setAttribute("aria-selected", String(n === selected)));
      input.setAttribute("aria-activedescendant", list.children[selected].id);
      list.children[selected].scrollIntoView({ block: "nearest" });
    };
    // The ID goes with the name, so that a name that several share stays the
    // one that was picked.
    const choose = (entry) => {
      input.value = entry.name;
      let id = form.querySelector(`input[name=${side}]`);
      if (!id) {
        id = Object.assign(document.createElement("input"), { type: "hidden", name: side });
        input.after(id);
      }
      id.value = entry.id;
      close();
      const empty = fields.find((f) => !f.value.trim());
      if (empty) empty.focus();
      else form.requestSubmit();
    };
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
      if (typed !== input.value || document.activeElement !== input) return;
      // An exact name comes first, then the order of the index.
      found = entries
        .filter((e) => {
          const all = plain([e.name, ...e.aliases].join("|"));
          return words.every((w) => all.includes(w));
        })
        .sort((x, y) => (plain(y.name) === plain(typed)) - (plain(x.name) === plain(typed)))
        .slice(0, 8);
      list.replaceChildren(...found.map((e, i) => {
        const option = Object.assign(document.createElement("li"), { id: `${input.id}-match-${i}` });
        option.setAttribute("role", "option");
        option.setAttribute("aria-selected", "false");
        option.append(line("match-name", e.name), line("match-kind", e.kind));
        const aliases = e.aliases.filter((a) => words.some((w) => plain(a).includes(w) && !plain(e.name).includes(w)));
        if (aliases.length) option.append(line("match-alias", "also " + aliases.join(", ")));
        return option;
      }));
      if (!found.length) list.append(Object.assign(document.createElement("li"), { className: "none", textContent: "No name matches." }));
      list.hidden = false;
      input.setAttribute("aria-expanded", "true");
      // Enter takes the first match, which is marked.
      selected = -1;
      input.removeAttribute("aria-activedescendant");
      select(0);
    };

    input.addEventListener("input", show);
    input.addEventListener("focus", () => input.select());
    input.addEventListener("blur", close);
    input.addEventListener("keydown", (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        if (list.hidden) show();
        else select(selected + (e.key === "ArrowDown" ? 1 : -1));
      } else if (e.key === "Escape" && !list.hidden) {
        e.preventDefault();
        close();
      } else if (e.key === "Enter" && !list.hidden && selected >= 0) {
        e.preventDefault();
        choose(found[selected]);
      }
    });
    // Pressing on the list must not take the focus from the field.
    list.addEventListener("pointerdown", (e) => e.preventDefault());
    list.addEventListener("click", (e) => {
      const option = e.target.closest("[role=option]");
      if (option) choose(found[[...list.children].indexOf(option)]);
    });
  }
})();

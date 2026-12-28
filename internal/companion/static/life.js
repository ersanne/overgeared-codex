// Draws a line through all lanes of a life at the chapter that is pointed at,
// and says the level that held there.
(() => {
  const life = document.querySelector("[data-life]");
  if (!life) return;
  const to = Number(life.dataset.to);
  const lines = [...life.querySelectorAll("[data-cross]")];
  const levels = [...life.querySelectorAll("[data-level]")].map((m) => [Number(m.dataset.chapter), m.dataset.level]);
  const said = document.createElement("p");
  said.className = "cross-says";
  said.hidden = true;
  life.append(said);

  const show = (e) => {
    const lane = lines[0]?.ownerSVGElement.getBoundingClientRect();
    const share = lane ? (e.clientX - lane.left) / lane.width : -1;
    const off = e.pointerType !== "mouse" || share < 0 || share > 1;
    said.hidden = off;
    for (const line of lines) line.setAttribute("visibility", off ? "hidden" : "visible");
    if (off) return;
    const n = Math.round(1 + share * (to - 1));
    const x = ((n - 1) / (to - 1)) * 100 + "%";
    for (const line of lines) {
      line.setAttribute("x1", x);
      line.setAttribute("x2", x);
    }
    const level = levels.filter(([chapter]) => chapter <= n).pop();
    said.textContent = level ? `ch. ${n} · level ${level[1]}` : `ch. ${n}`;
    const box = life.getBoundingClientRect();
    said.classList.toggle("before", share > 0.8);
    said.style.left = e.clientX - box.left + "px";
    said.style.top = e.clientY - box.top + "px";
  };
  life.addEventListener("pointermove", show);
  life.addEventListener("pointerleave", () => {
    said.hidden = true;
    for (const line of lines) line.setAttribute("visibility", "hidden");
  });
})();

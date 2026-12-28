// Opens the lists around what an address leads to. Some browsers do that by
// themselves.
const reveal = () => {
  const target = location.hash && document.getElementById(decodeURIComponent(location.hash.slice(1)));
  if (!target) return;
  let opened = false;
  for (let list = target.closest("details"); list; list = list.parentElement.closest("details")) {
    if (!list.open) opened = list.open = true;
  }
  if (opened) target.scrollIntoView();
};
addEventListener("hashchange", reveal);
reveal();

// Installs the service worker, which answers from then on, and asks it for the
// page.
(async () => {
  const says = document.querySelector("#says");
  const base = document.documentElement.dataset.base;
  try {
    if (!navigator.serviceWorker) throw new Error("this browser offers no service workers here. Private windows and addresses without https can be the reason");
    await navigator.serviceWorker.register(`${base}/worker.js`, { scope: `${base}/`, updateViaCache: "none" });
    await navigator.serviceWorker.ready;
    if (!navigator.serviceWorker.controller) {
      await new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
    }
    location.reload();
  } catch (err) {
    says.textContent = `The codex could not be started: ${err.message}.`;
  }
})();

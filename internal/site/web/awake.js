// Keeps the service worker from being stopped while a page is in view, because
// it takes a moment to start again.
(() => {
  const wake = () => {
    if (!document.hidden) navigator.serviceWorker?.controller?.postMessage("awake");
  };
  setInterval(wake, 20000);
  document.addEventListener("visibilitychange", wake);
})();

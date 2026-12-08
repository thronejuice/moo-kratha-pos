// Web Push only; no caching, the app needs the server anyway.
self.addEventListener("push", (event) => {
  const { id, title, body } = event.data.json();
  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      tag: `event-${id}`,
      icon: "/icon-192.png",
    }),
  );
});

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(
    self.clients
      .matchAll({ type: "window" })
      .then((all) => all.find((c) => new URL(c.url).pathname.startsWith("/t/"))?.focus()),
  );
});

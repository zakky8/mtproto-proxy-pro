// Asks the network first. If it does not answer within four seconds, the last page on this device is shown.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', (e) => {
  if (e.request.method !== 'GET' || !e.request.url.startsWith(self.registration.scope)) return;
  e.respondWith((async () => {
    const c = await caches.open('tgproxy'), old = await c.match(e.request, { ignoreSearch: true }), fresh = fetch(e.request);
    if (!old) return fresh;
    if (/\.[0-9a-f]{8}\.js$/.test(e.request.url)) { fresh.catch(() => {}); return old; } // the name changes with the content
    return Promise.race([fresh.then((r) => (r.ok ? r : old), () => old), new Promise((done) => { setTimeout(done, 4000, old); })]);
  })());
});

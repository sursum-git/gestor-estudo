self.addEventListener('push', event => {
  let message = {title:'Gestor de Estudos', body:'Há avisos de estudo para consultar.'};
  try { message = Object.assign(message, event.data ? event.data.json() : {}); } catch (_) {}
  const target = new URL(message.url || '/', self.location.origin);
  const valid = target.origin === self.location.origin && target.pathname === '/tarefa' && /^\d+$/.test(target.searchParams.get('id') || '') && [...target.searchParams.keys()].length === 1;
  event.waitUntil(self.registration.showNotification(message.title, {body: message.body, tag: 'gestor-estudos', data: {url: valid ? target.pathname + target.search : '/'}}));
});
self.addEventListener('notificationclick', event => {
  event.notification.close();
  const target = new URL((event.notification.data || {}).url || '/', self.location.origin);
  const url = target.origin === self.location.origin && (target.pathname === '/' || (target.pathname === '/tarefa' && /^\d+$/.test(target.searchParams.get('id') || '') && [...target.searchParams.keys()].length === 1)) ? target.pathname + target.search : '/';
  event.waitUntil(clients.matchAll({type:'window', includeUncontrolled:true}).then(windows => {
    for (const client of windows) if (new URL(client.url).origin === self.location.origin) return client.navigate(url).then(window => window ? window.focus() : clients.openWindow(url));
    return clients.openWindow(url);
  }));
});

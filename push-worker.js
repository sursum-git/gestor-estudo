self.addEventListener('push', event => {
  let message = {title:'Gestor de Estudos', body:'Há avisos de estudo para consultar.'};
  try { message = Object.assign(message, event.data ? event.data.json() : {}); } catch (_) {}
  event.waitUntil(self.registration.showNotification(message.title, {body: message.body, tag: 'gestor-estudos'}));
});
self.addEventListener('notificationclick', event => {
  event.notification.close();
  event.waitUntil(clients.matchAll({type:'window', includeUncontrolled:true}).then(windows => {
    for (const client of windows) if (new URL(client.url).origin === self.location.origin) return client.focus();
    return clients.openWindow('/planejamento');
  }));
});

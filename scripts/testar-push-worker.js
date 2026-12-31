const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

function worker() {
  const handlers = {};
  const result = {};
  const self = {
    location: { origin: 'https://estudos.example.com' },
    addEventListener: (name, fn) => { handlers[name] = fn; },
    registration: { showNotification: async (title, options) => { result.title = title; result.options = options; } }
  };
  const clients = {
    matchAll: async () => [],
    openWindow: async url => { result.opened = url; }
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, '..', 'push-worker.js'), 'utf8'), { self, clients, URL });
  return { handlers, result, clients };
}

test('notificação mostra a tarefa e abre seu endereço', async () => {
  const { handlers, result } = worker();
  let pending;
  handlers.push({ data: { json: () => ({ title: 'Gestudos', body: 'Ana · Matemática · Dever', url: '/tarefa?id=42' }) }, waitUntil: p => { pending = p; } });
  await pending;
  assert.equal(result.options.body, 'Ana · Matemática · Dever');
  assert.equal(result.options.data.url, '/tarefa?id=42');
  handlers.notificationclick({ notification: { data: result.options.data, close() {} }, waitUntil: p => { pending = p; } });
  await pending;
  assert.equal(result.opened, '/tarefa?id=42');
});

test('notificação não abre destinos externos ou rotas arbitrárias', async () => {
  const { handlers, result } = worker();
  let pending;
  handlers.push({ data: { json: () => ({ url: 'https://example.org/tarefa?id=42' }) }, waitUntil: p => { pending = p; } });
  await pending;
  assert.equal(result.options.data.url, '/');
  handlers.notificationclick({ notification: { data: { url: '//example.org' }, close() {} }, waitUntil: p => { pending = p; } });
  await pending;
  assert.equal(result.opened, '/');
});

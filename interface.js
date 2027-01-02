document.documentElement.classList.add('js');
(() => {
  const pending = new Map();
  function restore() {
    for (const [button, text] of pending) {
      button.disabled = false;
      button.textContent = text;
      button.removeAttribute('aria-busy');
    }
    pending.clear();
  }
  window.addEventListener('pageshow', restore);
  document.addEventListener('submit', event => {
    if (event.defaultPrevented || event.target.method.toLowerCase() !== 'get') return;
    const button = event.submitter;
    if (!(button instanceof HTMLButtonElement) || button.disabled) return;
    pending.set(button, button.textContent);
    button.textContent = 'Processando…';
    button.setAttribute('aria-busy', 'true');
    // Preserva o valor do botão no envio antes de desabilitá-lo.
    setTimeout(() => { if (pending.has(button)) button.disabled = true; }, 0);
  });
})();

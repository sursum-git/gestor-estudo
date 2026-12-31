(() => {
  const search = document.getElementById('bncc-busca-materia');
  const code = document.getElementById('bncc-codigo-materia');
  const results = document.getElementById('bncc-resultados-materia');
  const status = document.getElementById('bncc-status-materia');
  if (!search || !code || !results || !status) return;

  let timer;
  let sequence = 0;
  search.addEventListener('input', () => {
    search.setCustomValidity('');
    code.value = '';
    results.replaceChildren();
    clearTimeout(timer);
    const current = ++sequence;
    const query = search.value.trim();
    if (query.length < 2) {
      status.textContent = 'Digite pelo menos duas letras ou um código para buscar.';
      return;
    }
    status.textContent = 'Pesquisando habilidades...';
    timer = setTimeout(async () => {
      try {
        const response = await fetch('/bncc-sugestoes?busca=' + encodeURIComponent(query), { credentials: 'same-origin' });
        if (!response.ok) throw new Error('Falha na busca');
        const items = await response.json();
        if (current !== sequence) return;
        results.replaceChildren();
        status.textContent = items.length ? 'Selecione uma habilidade. São mostrados até 20 resultados.' : 'Nenhuma habilidade encontrada. Tente outro termo.';
        for (const item of items) {
          const li = document.createElement('li');
          const button = document.createElement('button');
          button.type = 'button';
          button.textContent = item.codigo + ' · ' + item.disciplina + ' · ' + item.texto;
          button.addEventListener('click', () => {
            code.value = item.codigo;
            search.value = item.codigo;
            search.setCustomValidity('');
            status.textContent = 'Selecionada: ' + item.codigo + ' · ' + item.texto;
            results.replaceChildren();
          });
          li.append(button);
          results.append(li);
        }
      } catch (_) {
        if (current === sequence) status.textContent = 'Não foi possível buscar. Use o link para consultar a biblioteca da BNCC.';
      }
    }, 250);
  });
  search.form.addEventListener('submit', (event) => {
    if (search.value.trim() && !code.value) {
      event.preventDefault();
      search.setCustomValidity('Selecione uma habilidade da lista ou limpe a busca.');
      search.reportValidity();
    }
  });
})();

(() => {
  const permission = document.getElementById("ativar-avisos");
  const status = document.getElementById("estado-avisos");
  if (permission) permission.addEventListener("click", async () => {
    if (!("Notification" in window)) { status.textContent = "Este navegador não oferece notificações."; return; }
    const result = await Notification.requestPermission();
    if (result !== "granted") { status.textContent = "As notificações não foram autorizadas no navegador."; return; }
    let etapa = 'configuracao';
    try {
      const config = await (await fetch('/push')).json();
      if (!config.disponivel || !('serviceWorker' in navigator) || !('PushManager' in window)) {
        status.textContent = 'Notificações ativadas com o sistema aberto. Push ainda não está disponível neste dispositivo ou servidor.'; return;
      }
      etapa = 'preparacao';
      const worker = await navigator.serviceWorker.register('/push-worker.js');
      let subscription = await worker.pushManager.getSubscription();
      if (!subscription) {
        const value = config.publica.replace(/-/g,'+').replace(/_/g,'/');
        const bytes = Uint8Array.from(atob(value + '='.repeat((4-value.length%4)%4)), c => c.charCodeAt(0));
        etapa = 'dispositivo';
        subscription = await worker.pushManager.subscribe({userVisibleOnly:true, applicationServerKey:bytes});
      }
      const data = subscription.toJSON();
      etapa = 'servidor';
      const response = await fetch('/push',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:new URLSearchParams({acao:'registrar',endpoint:data.endpoint,p256dh:data.keys.p256dh,auth:data.keys.auth})});
      if (!response.ok) throw new Error('Falha no registro');
      status.textContent = 'Notificações push ativadas neste dispositivo.';
    } catch (_) {
      const mensagens = {
        configuracao: 'Não foi possível consultar a configuração de notificações. Confira a conexão e entre novamente no sistema.',
        preparacao: 'Não foi possível preparar as notificações. Abra o endereço diretamente no Chrome atualizado e tente novamente.',
        dispositivo: 'O celular não conseguiu registrar as notificações. Abra o endereço diretamente no Chrome e confira as permissões de notificações.',
        servidor: 'O servidor não aceitou o registro do dispositivo. Entre novamente e tente ativar as notificações.'
      };
      status.textContent = mensagens[etapa];
    }
  });
  const disable = document.getElementById('desativar-push');
  if (disable) disable.addEventListener('click', async () => {
    try {
      const worker = await navigator.serviceWorker.getRegistration('/');
      const subscription = worker && await worker.pushManager.getSubscription();
      if (subscription) {
        const response = await fetch('/push',{method:'POST',headers:{'Content-Type':'application/x-www-form-urlencoded'},body:new URLSearchParams({acao:'remover',endpoint:subscription.endpoint})});
        if (!response.ok) throw new Error('Falha no cancelamento');
        await subscription.unsubscribe();
      }
      status.textContent='Notificações push desativadas neste dispositivo.';
    } catch (_) { status.textContent='Não foi possível desativar o push; tente novamente.'; }
  });
  let region;
  async function updateAlerts() {
    try {
      const response = await fetch("/avisos-estudo", { headers: { Accept: "application/json" } });
      if (!response.ok || !(response.headers.get("content-type") || "").includes("application/json")) return;
      const alerts = await response.json();
      if (!region) { region = document.createElement("section"); region.className = "study-alerts box"; region.setAttribute("aria-label", "Avisos de estudos"); region.setAttribute("aria-live", "polite"); (document.querySelector("main") || document.body).prepend(region); }
      region.replaceChildren(); region.hidden = alerts.length === 0;
      if (!alerts.length) return;
      const title = document.createElement("h2"); title.textContent = "Avisos de estudos"; region.append(title);
      for (const alert of alerts) {
        const row = document.createElement("div"); row.className = "study-alert-row";
        const text = document.createElement("span"); text.textContent = alert.texto;
        const read = document.createElement("button"); read.type = "button"; read.textContent = "Marcar como lido";
        read.addEventListener("click", async () => {
          read.disabled = true;
          try { const res = await fetch("/avisos-estudo", {method:"POST", headers:{"Content-Type":"application/x-www-form-urlencoded"}, body:new URLSearchParams({id:String(alert.id)})}); if (!res.ok) throw new Error(); await updateAlerts(); }
          catch { read.disabled = false; read.textContent = "Não foi possível salvar; tentar novamente"; }
        });
        row.append(text,read); region.append(row);
      }
      if ("Notification" in window && Notification.permission === "granted") {
        const key = "estudos-avisos-notificados";
        let seen = []; try { seen = JSON.parse(sessionStorage.getItem(key) || "[]"); } catch {}
        const unseen = alerts.filter(a => !seen.includes(a.id));
        if (unseen.length) { new Notification("Gestor de Estudos", {body:unseen.some(a => a.texto.startsWith("Tarefa atrasada:")) ? "Há tarefas atrasadas para consultar." : "Há avisos de estudo para consultar e marcar como lidos."}); try { sessionStorage.setItem(key,JSON.stringify([...new Set([...seen,...unseen.map(a=>a.id)])].slice(-500))); } catch {} }
      }
    } catch { /* A navegação continua disponível se os avisos estiverem temporariamente indisponíveis. */ }
  }
  updateAlerts(); setInterval(updateAlerts,60000);
})();

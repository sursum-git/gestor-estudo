const menuButton = document.querySelector(".menu-toggle");
if (menuButton) {
  const sidebar = menuButton.closest("aside");
  sidebar.classList.add("menu-ready");
  menuButton.addEventListener("click", () => {
    const open = sidebar.classList.toggle("menu-open");
    menuButton.setAttribute("aria-expanded", String(open));
    menuButton.textContent = open ? "✕ Fechar" : "☰ Menu";
  });
}
const dashboardButton = document.querySelector('.dashboard-toggle');
if (dashboardButton) {
  const menu = dashboardButton.closest('.dashboard-menu');
  menu.classList.add('menu-ready');
  dashboardButton.addEventListener('click', () => {
    const open = menu.classList.toggle('menu-open');
    dashboardButton.setAttribute('aria-expanded', String(open));
    dashboardButton.textContent = open ? '✕ Fechar' : '☰ Menu';
  });
}

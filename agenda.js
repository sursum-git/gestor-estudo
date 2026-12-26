const enrollment = document.querySelector('select[name="dia_id"]');
const subject = document.querySelector('select[name="materia"]');
const subjects = [...subject.options].slice(1);
function showSubjects() {
  const gallery = document.querySelector("details[data-day]");
  if (gallery) gallery.hidden = gallery.dataset.day !== enrollment.value;
  const previous = subject.value;
  const matches = subjects.filter(option => option.dataset.enrollment === enrollment.selectedOptions[0]?.dataset.enrollment);
  subject.replaceChildren(subject.options[0], ...matches);
  subject.value = matches.some(option => option.value === previous) ? previous : "";
  subject.options[0].textContent = !enrollment.value ? "Escolha o dia primeiro" :
    matches.length ? "Sem matéria específica" : "Nenhuma matéria cadastrada";
  subject.disabled = !matches.length;
}
enrollment.addEventListener("change", showSubjects);
window.addEventListener("pageshow", showSubjects);
showSubjects();

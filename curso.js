const school = document.querySelector('select[name="escola"]');
const course = document.querySelector('select[name="curso"]');
if (school && course) {
  const options = [...course.options].slice(1);
  const update = () => {
    const selected = course.value;
    const matching = options.filter(option => option.dataset.enrollment === school.value);
    course.replaceChildren(course.options[0], ...matching);
    course.value = matching.some(option => option.value === selected) ? selected : '';
    course.disabled = !school.value;
    course.options[0].textContent = school.value ? 'Sem curso vinculado' : 'Escolha a escola primeiro';
  };
  school.addEventListener('change', update);
  window.addEventListener('pageshow', update);
  update();
}

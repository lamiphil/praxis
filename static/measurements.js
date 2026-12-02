// Toggles the numeric vs scale fields in the Mesures forms. No-JS fallback:
// server-side rendering already hides the right set based on the saved kind.

function updateFormFields(form) {
  const kindSelect = form.querySelector('[data-measurement-kind]');
  if (!kindSelect) return;
  const isScale = kindSelect.value === 'scale';
  form.querySelectorAll('[data-measurement-field]').forEach((element) => {
    const field = element.getAttribute('data-measurement-field');
    const show = field === 'scale' ? isScale : !isScale;
    element.hidden = !show;
    // Toggle `required` on inputs that must be filled in numeric mode.
    const input = element.querySelector('input');
    if (!input) return;
    const originallyRequired = input.getAttribute('data-required') === '1' || input.hasAttribute('required');
    if (field === 'min' || field === 'max') {
      input.toggleAttribute('required', !isScale);
      input.setAttribute('data-required', !isScale ? '1' : '0');
    } else {
      input.toggleAttribute('required', show && originallyRequired);
    }
  });
}

document.querySelectorAll('form.measurement-form').forEach((form) => {
  updateFormFields(form);
  const kindSelect = form.querySelector('[data-measurement-kind]');
  if (kindSelect) {
    kindSelect.addEventListener('change', () => updateFormFields(form));
  }
});

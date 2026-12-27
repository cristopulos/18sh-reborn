// modal.ts - keyboard focus in a dialog that covers the page.

const FOCUSABLE = 'button:not(:disabled), a[href], select:not(:disabled), input:not(:disabled), [tabindex="0"]';

/** Moves focus into the dialog, keeps Tab inside it and gives focus back when it closes. */
export function modal(node: HTMLElement) {
  const before = document.activeElement as HTMLElement | null;
  const stops = () => [...node.querySelectorAll<HTMLElement>(FOCUSABLE)].filter((el) => el.offsetParent !== null);

  function onKeydown(event: KeyboardEvent) {
    if (event.key !== 'Tab') return;
    const all = stops();
    const at = all.indexOf(document.activeElement as HTMLElement);
    const next = event.shiftKey ? (at <= 0 ? all.length - 1 : -1) : at === all.length - 1 ? 0 : -1;
    if (next < 0 && at >= 0) return;
    event.preventDefault();
    (all[Math.max(0, next)] ?? node).focus();
  }

  node.addEventListener('keydown', onKeydown);
  node.focus();
  return {
    destroy() {
      node.removeEventListener('keydown', onKeydown);
      before?.focus();
    },
  };
}

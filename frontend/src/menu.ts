import { h } from './util';

export type MenuItem =
  | {
      label: string;
      run: () => void;
      /** secondary text shown after the label (e.g. the folder of a file) */
      detail?: string;
      title?: string;
      disabled?: boolean;
      /** a pin at the left edge (shown on hover, or always when pinned); clicking it toggles without closing the menu */
      pin?: { pinned: boolean; set: (pinned: boolean) => void };
    }
  | '-';

// Static, trusted icon markup (no user data).
const pinIcon =
  '<svg viewBox="0 0 16 16" aria-hidden="true"><g transform="rotate(45 8 8)"><path d="M6.3 2.5v3.8L4 9h8L9.7 6.3V2.5z" fill="currentColor"/><path d="M5.2 2.2h5.6M8 9v5.5" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"/></g></svg>';

let open: HTMLElement | null = null;
let onClosed: (() => void) | null = null;

export function closeMenu(): void {
  open?.remove();
  open = null;
  const cb = onClosed;
  onClosed = null;
  cb?.();
}

/** Shows a context menu at client coordinates. `onClose` runs when it closes. */
export function showMenu(items: MenuItem[], x: number, y: number, onClose?: () => void): void {
  closeMenu();
  onClosed = onClose ?? null;
  const pins = items.some((it) => it !== '-' && it.pin);
  const el = h('div', { class: `mdv-menu${pins ? ' has-pins' : ''}`, role: 'menu' });
  for (const it of items) {
    if (it === '-') {
      el.append(h('div', { class: 'mdv-menu-separator' }));
      continue;
    }
    const row = h('div', { class: `mdv-menu-item${it.disabled ? ' is-disabled' : ''}`, role: 'menuitem' });
    if (it.detail === undefined) row.textContent = it.label;
    else row.append(h('span', { class: 'mdv-menu-item-label', text: it.label }), h('span', { class: 'mdv-menu-item-detail', text: it.detail }));
    if (it.title) row.title = it.title;
    const pin = it.pin;
    if (pin) {
      const btn = h('span', { class: 'mdv-menu-item-pin', role: 'button' });
      btn.innerHTML = pinIcon;
      const show = () => {
        row.classList.toggle('is-pinned', pin.pinned);
        btn.title = pin.pinned ? 'Unpin' : 'Pin (keep in the list)';
      };
      show();
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        pin.pinned = !pin.pinned;
        show();
        pin.set(pin.pinned);
      });
      row.prepend(btn);
    } else if (pins) {
      row.prepend(h('span', { class: 'mdv-menu-item-pin is-empty' }));
    }
    row.addEventListener('click', () => {
      if (it.disabled) return;
      closeMenu();
      it.run();
    });
    el.append(row);
  }
  document.body.append(el);
  const r = el.getBoundingClientRect();
  el.style.left = `${Math.min(x, window.innerWidth - r.width - 4)}px`;
  el.style.top = `${Math.min(y, window.innerHeight - r.height - 4)}px`;
  open = el;
}

document.addEventListener('mousedown', (e) => {
  if (open && !open.contains(e.target as Node)) closeMenu();
});
document.addEventListener(
  'keydown',
  (e) => {
    if (open && e.key === 'Escape') {
      e.stopPropagation();
      closeMenu();
    }
  },
  true,
);
window.addEventListener('blur', closeMenu);

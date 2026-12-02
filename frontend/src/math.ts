// LaTeX math: the Go side writes the TeX source as text into span.mdv-math
// (inline) / .mdv-math.is-display; here it is typeset with KaTeX (loaded on
// first use). The source comes from the document: no \href / \url /
// \includegraphics (trust: false), and limits on size and macro expansion.
import { errMessage } from './util';

/** Typesets the formulas inside root. Returns an error message when KaTeX cannot be loaded. */
export async function renderMath(root: HTMLElement): Promise<string | null> {
  const els = Array.from(root.querySelectorAll<HTMLElement>('.mdv-math')).filter((el) => el.dataset.tex === undefined);
  if (!els.length) return null;
  let katex: typeof import('katex').default;
  try {
    katex = (await import('./katex')).default;
  } catch (e) {
    return `Math unavailable: ${errMessage(e)}`;
  }
  for (const el of els) {
    const tex = el.textContent ?? '';
    const display = el.classList.contains('is-display');
    try {
      katex.render(tex, el, {
        displayMode: display,
        throwOnError: true,
        trust: false,
        strict: 'ignore',
        maxSize: 50,
        maxExpand: 1000,
        output: 'htmlAndMathml',
      });
      el.dataset.tex = tex;
      el.classList.remove('is-error');
    } catch (e) {
      // keep the source visible, with the reason on hover
      el.textContent = tex;
      el.classList.add('is-error');
      el.title = errMessage(e).replace(/^KaTeX parse error: /, '');
    }
  }
  return null;
}

/** The formula as it was written: $tex$ or $$tex$$. */
export function texOf(el: HTMLElement): string {
  const tex = el.dataset.tex ?? el.textContent ?? '';
  return el.classList.contains('is-display') ? `$$${tex}$$` : `$${tex}$`;
}

/**
 * The selected text with typeset formulas replaced by their TeX source. A
 * selection that starts or ends inside a formula takes the whole formula.
 * Returns null when the selection contains no typeset formula.
 */
export function selectionWithTex(sel: Selection, root: HTMLElement): string | null {
  if (!sel.rangeCount || sel.isCollapsed) return null;
  const range = sel.getRangeAt(0);
  const mathOf = (n: Node) => (n instanceof Element ? n : n.parentElement)?.closest<HTMLElement>('.mdv-math[data-tex]') ?? null;
  const start = mathOf(range.startContainer);
  const end = mathOf(range.endContainer);
  const inside = Array.from(root.querySelectorAll<HTMLElement>('.mdv-math[data-tex]')).filter((el) => range.intersectsNode(el));
  if (!inside.length) return null;
  const r = range.cloneRange();
  if (start) r.setStartBefore(start);
  if (end) r.setEndAfter(end);
  // swap each formula for its source just while the text is read (layout
  // aware line breaks come from the selection, not from textContent)
  const saved = inside.map((el) => [el, Array.from(el.childNodes)] as const);
  try {
    for (const el of inside) el.replaceChildren(texOf(el));
    const tmp = window.getSelection();
    if (!tmp) return null;
    tmp.removeAllRanges();
    tmp.addRange(r);
    return tmp.toString();
  } finally {
    for (const [el, kids] of saved) el.replaceChildren(...kids);
    // r lies outside the swapped contents, so it is intact (the original
    // range may have collapsed when its ends were inside a formula)
    const s = window.getSelection();
    s?.removeAllRanges();
    s?.addRange(r);
  }
}

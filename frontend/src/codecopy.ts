/**
 * The source text of a code block, for the copy button. textContent, not
 * innerText: chroma's lines are display:block and also end in "\n", so
 * innerText doubles every line break. Words removed by an inline diff are
 * left out; one trailing newline is dropped.
 */
export function codeText(pre: Element | null): string {
  if (!pre) return '';
  const copy = pre.cloneNode(true) as Element;
  copy.querySelectorAll('.mdv-diff-word-del').forEach((d) => d.remove());
  return (copy.textContent ?? '').replace(/\n$/, '');
}

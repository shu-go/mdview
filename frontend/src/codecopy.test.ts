// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest';
import { codeText } from './codecopy';

/** A code block as chroma renders it: one display:block span per line, each ending in "\n". */
function pre(html: string): HTMLElement {
  const el = document.createElement('pre');
  el.className = 'chroma';
  el.innerHTML = html;
  return el;
}

describe('codeText', () => {
  it('keeps one line break per line (no doubling by block lines)', () => {
    const p = pre('<code><span class="line"><span class="cl">a := 1\n</span></span><span class="line"><span class="cl">b := 2\n</span></span></code>');
    expect(codeText(p)).toBe('a := 1\nb := 2');
  });

  it('keeps blank lines and indentation', () => {
    const p = pre('<code><span class="line">if x {\n</span><span class="line">\n</span><span class="line">\treturn\n</span><span class="line">}\n</span></code>');
    expect(codeText(p)).toBe('if x {\n\n\treturn\n}');
  });

  it('leaves out words removed by an inline diff, keeps inserted ones', () => {
    const p = pre('<code><span class="line">x = <del class="mdv-diff-word-del">1</del><ins class="mdv-diff-word-ins">2</ins>\n</span></code>');
    expect(codeText(p)).toBe('x = 2');
  });

  it('returns an empty string without a block', () => {
    expect(codeText(null)).toBe('');
  });
});

export function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | boolean | undefined> = {},
  ...children: (Node | string | null | undefined)[]
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === false) continue;
    if (k === 'class') el.className = String(v);
    else if (k === 'text') el.textContent = String(v);
    else el.setAttribute(k, v === true ? '' : String(v));
  }
  for (const c of children) {
    if (c === null || c === undefined) continue;
    el.append(c);
  }
  return el;
}

export function basename(p: string): string {
  const parts = p.split(/[\\/]/);
  return parts[parts.length - 1] || p;
}

export function dirname(p: string): string {
  const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
  return i > 0 ? p.slice(0, i) : p;
}

export function samePath(a: string, b: string, caseInsensitive: boolean): boolean {
  return caseInsensitive ? a.toLowerCase() === b.toLowerCase() : a === b;
}

/** Whether path is inside dir (case-insensitive, like isUnder in Go). */
export function isUnder(path: string, dir: string): boolean {
  const p = path.toLowerCase();
  const d = dir.toLowerCase();
  // a drive root ("Z:\") ends with the separator
  return p.length > d.length && p.startsWith(d) && (/[\\/]$/.test(d) || /[\\/]/.test(p[d.length]));
}

/** Whether removing a file or folder from the list takes path with it:
 *  not when a folder that is still open contains it. */
export function isRemovedWith(path: string, removed: string, openFolders: string[]): boolean {
  return (path === removed || isUnder(path, removed)) && !openFolders.some((f) => isUnder(path, f));
}

export function isEditableTarget(t: EventTarget | null): boolean {
  if (!(t instanceof HTMLElement)) return false;
  return t.isContentEditable || t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT';
}

export function errMessage(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === 'string') return e;
  try {
    return JSON.stringify(e);
  } catch {
    return String(e);
  }
}

/** Label of a directory group: "folder/sub/dir" inside an opened folder, else the full path. */
export function groupLabel(dir: string, root: string): string {
  if (!root) return dir;
  const sep = root.includes('\\') ? '\\' : '/';
  // a drive root ("Z:\") ends with the separator
  const strip = (s: string) => (s.length > 1 && s.endsWith(sep) ? s.slice(0, -1) : s);
  root = strip(root);
  const base = root.split(/[\\/]/).filter(Boolean).pop() ?? root;
  if (strip(dir) === root) return base;
  if (dir.startsWith(root + sep)) return base + '/' + dir.slice(root.length + 1).split(/[\\/]/).join('/');
  return dir;
}

/** Splits a group label into its parent part (ending with the separator)
 *  and the last folder name: "docs/sub/x" -> ["docs/sub/", "x"]. */
export function splitLeaf(label: string): [string, string] {
  const m = /^(.*[\\/])([^\\/]+)[\\/]?$/.exec(label);
  return m ? [m[1], m[2]] : ['', label];
}


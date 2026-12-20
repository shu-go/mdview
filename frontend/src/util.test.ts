import { describe, expect, it } from 'vitest';
import { isRemovedWith } from './util';

describe('isRemovedWith', () => {
  it('takes the file itself and the files in a folder', () => {
    expect(isRemovedWith('C:\\d\\a.md', 'C:\\d\\a.md', [])).toBe(true);
    expect(isRemovedWith('C:\\d\\sub\\a.txt', 'C:\\d', [])).toBe(true);
    expect(isRemovedWith('/d/a.md', '/d', [])).toBe(true);
    expect(isRemovedWith('Z:\\a.md', 'Z:\\', [])).toBe(true);
  });
  it('leaves other files', () => {
    expect(isRemovedWith('C:\\d\\b.md', 'C:\\d\\a.md', [])).toBe(false);
    expect(isRemovedWith('C:\\dother\\a.md', 'C:\\d', [])).toBe(false);
  });
  it('keeps files in a folder that is still open', () => {
    expect(isRemovedWith('C:\\d\\sub\\a.md', 'C:\\d', ['C:\\d\\sub'])).toBe(false);
    expect(isRemovedWith('C:\\d\\sub\\a.md', 'C:\\d\\sub', ['C:\\d'])).toBe(false);
    expect(isRemovedWith('C:\\d\\a.md', 'C:\\d', ['C:\\d\\sub'])).toBe(true);
  });
});

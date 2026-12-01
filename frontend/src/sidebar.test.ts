// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest';
import { groupLabel, splitLeaf } from './sidebar';

describe('splitLeaf', () => {
  it('splits off the last folder name', () => {
    expect(splitLeaf('docs/sub/x')).toEqual(['docs/sub/', 'x']);
    expect(splitLeaf('C:\\a\\docs2')).toEqual(['C:\\a\\', 'docs2']);
    expect(splitLeaf('docs')).toEqual(['', 'docs']);
    expect(splitLeaf('C:\\')).toEqual(['', 'C:\\']);
    expect(splitLeaf('/')).toEqual(['', '/']);
  });
});

describe('groupLabel', () => {
  it('shows paths relative to the opened folder', () => {
    expect(groupLabel('C:\\a\\docs', 'C:\\a\\docs')).toBe('docs');
    expect(groupLabel('C:\\a\\docs\\sub\\x', 'C:\\a\\docs')).toBe('docs/sub/x');
    expect(groupLabel('/home/u/docs/sub', '/home/u/docs')).toBe('docs/sub');
    expect(groupLabel('C:\\a\\docs2', 'C:\\a\\docs')).toBe('C:\\a\\docs2');
    expect(groupLabel('C:\\other', '')).toBe('C:\\other');
    expect(groupLabel('Z:\\', 'Z:\\')).toBe('Z:');
    expect(groupLabel('Z:\\sub\\x', 'Z:\\')).toBe('Z:/sub/x');
  });
});

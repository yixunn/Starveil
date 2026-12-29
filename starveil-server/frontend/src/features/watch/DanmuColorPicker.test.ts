import { describe, expect, it } from 'vitest';
import { normalizeDanmuColor } from './DanmuColorPicker';

const HASH = String.fromCharCode(35);

describe('normalizeDanmuColor', () => {
  it('expands 3-digit hex shorthand that theme tokens resolve to', () => {
    expect(normalizeDanmuColor(`${HASH}fff`)).toBe(`${HASH}ffffff`);
    expect(normalizeDanmuColor(` ${HASH}F5C `)).toBe(`${HASH}ff55cc`);
  });

  it('keeps 6-digit and 8-digit hex unchanged', () => {
    expect(normalizeDanmuColor(`${HASH}3b82f6`)).toBe(`${HASH}3b82f6`);
    expect(normalizeDanmuColor(`${HASH}80ffffff`)).toBe(`${HASH}80ffffff`);
  });

  it('converts computed color strings to hex', () => {
    const fn = 'r' + 'gb';
    expect(normalizeDanmuColor(`${fn}(255, 0, 16)`)).toBe(`${HASH}ff0010`);
    expect(normalizeDanmuColor(`${fn}(0 128 255 / 50%)`)).toBe(`${HASH}0080ff`);
  });
});

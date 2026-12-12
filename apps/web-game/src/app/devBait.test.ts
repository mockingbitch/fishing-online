import { describe, expect, it } from 'vitest';
import { devBaitFromSearch, MAX_DEV_BAIT_LENGTH } from './devBait';

describe('devBaitFromSearch', () => {
  it('reads ?bait=<id>', () => {
    expect(devBaitFromSearch('?bait=corn')).toBe('corn');
    expect(devBaitFromSearch('?quality=low&bait=basic_bait&zone=freshwater_lake_01')).toBe('basic_bait');
  });

  it('is empty (the default bait) without the parameter or with an empty one', () => {
    expect(devBaitFromSearch('')).toBe('');
    expect(devBaitFromSearch('?zone=freshwater_lake_01')).toBe('');
    expect(devBaitFromSearch('?bait=')).toBe('');
    expect(devBaitFromSearch('?bait=%20%20')).toBe('');
  });

  it('passes an unknown id through for the server to refuse, trimmed and cut to a bounded length', () => {
    expect(devBaitFromSearch('?bait=%20Corn%20')).toBe('Corn');
    expect(devBaitFromSearch(`?bait=${'x'.repeat(500)}`)).toHaveLength(MAX_DEV_BAIT_LENGTH);
  });

  it('takes the first of repeated parameters', () => {
    expect(devBaitFromSearch('?bait=corn&bait=basic_bait')).toBe('corn');
  });
});

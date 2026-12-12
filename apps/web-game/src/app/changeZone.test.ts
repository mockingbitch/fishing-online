import { describe, expect, it } from 'vitest';
import { changeZone } from './changeZone';

describe('changeZone', () => {
  it('sends LeaveSession before the page navigates, and keeps the other URL parameters', () => {
    const calls: string[] = [];
    const location = { search: '?quality=low&debug=1&zone=freshwater_lake_01', assign: (url: string) => void calls.push(`assign ${url}`) };
    changeZone('channel_flat_01', () => calls.push('leave'), location);
    expect(calls).toHaveLength(2);
    expect(calls[0]).toBe('leave');
    const url = new URLSearchParams(calls[1]!.slice('assign ?'.length));
    expect(url.get('zone')).toBe('channel_flat_01');
    expect(url.get('quality')).toBe('low');
    expect(url.get('debug')).toBe('1');
    expect([...url.keys()]).toHaveLength(3);
  });

  it('drops the dev bait parameter: a bait belongs to the zone it was chosen in', () => {
    const urls: string[] = [];
    changeZone('channel_flat_01', null, { search: '?bait=corn&quality=low&zone=freshwater_lake_01', assign: (url) => void urls.push(url) });
    const url = new URLSearchParams(urls[0]!.slice(1));
    expect(url.has('bait')).toBe(false);
    expect(url.get('zone')).toBe('channel_flat_01');
    expect(url.get('quality')).toBe('low');
  });

  it('still navigates when there is no game to leave yet', () => {
    const urls: string[] = [];
    changeZone('channel_flat_01', null, { search: '', assign: (url) => void urls.push(url) });
    expect(urls).toEqual(['?zone=channel_flat_01']);
  });
});

import { describe, expect, it } from 'vitest';
import { GameClient } from '../../net/gameClient';
import { FakeServer } from '../../net/testing/fakeServer';
import { SimNetwork } from '../../net/testing/simNetwork';
import { sessionTiming } from '../../net/sessionTiming';
import { loadZone, DEFAULT_ZONE_ID } from '../world/zone';
import { RemoteActivity } from './remoteActivity';
import { nameplateAlpha, remoteConfig } from './remoteConfig';
import { createRemotePose } from './snapshotBuffer';

const zone = loadZone(DEFAULT_ZONE_ID);

describe('another player who stops playing (enforcePresence on, as the Phase 4 server)', () => {
  it('shows as away after awayAfterS without PlayerMove: the name fades; back to full when they play again; the seat stays', () => {
    const net = new SimNetwork();
    const server = new FakeServer({ zone, tickRateHz: 30, maxPlayers: 8 });
    const client = (userId: string, displayName: string) =>
      new GameClient({
        transport: net.transportTo(server, 0, { userId, displayName }),
        zoneId: zone.id,
        joinTimeoutMs: 6000,
        snapshotTimeoutMs: 60_000,
        pingIntervalMs: 1000,
        housekeepingIntervalMs: 500,
        now: net.now,
        timers: net.timers,
      });
    const me = client('u-me', 'Me');
    const other = client('u-lan', 'Lan');
    const activity = new RemoteActivity((id) => me.players.get(id)?.displayName ?? '');
    me.onRemote = (event) => activity.receive(event);
    me.connect();
    other.connect();
    net.advance(10);
    const otherId = other.getView().state.kind === 'joined' ? (other.getView().state as { playerId: number }).playerId : -1;
    expect(me.players.get(otherId)?.displayName).toBe('Lan');

    let seq = 0;
    let otherPlays = true;
    const pose = createRemotePose();
    const awayNow = () => {
      expect(activity.positions.sample(otherId, activity.positions.newestTick(otherId), pose)).toBe(true);
      return pose.away;
    };
    const run = (ms: number) => {
      for (let t = 0; t < ms; t += 1000 / 30) {
        net.advance(1000 / 30);
        if (otherPlays) other.sendMove(++seq, { dirX: 0, dirZ: 0, run: false, yaw: 0 });
        server.step();
      }
      net.advance(1);
    };

    run(1000);
    expect(awayNow()).toBe(false);
    expect(nameplateAlpha(pose.away)).toBe(1);

    // Tab hidden: no more PlayerMove, pings go on.
    otherPlays = false;
    run(sessionTiming.awayAfterS * 1000 - 300);
    expect(awayNow()).toBe(false);
    run(600);
    expect(awayNow()).toBe(true);
    expect(nameplateAlpha(pose.away)).toBe(remoteConfig.nameplate.awayAlpha);
    run(20_000);
    expect(awayNow()).toBe(true);
    expect(me.players.has(otherId)).toBe(true);
    expect(server.seatOf('u-lan')).toMatchObject({ connected: true, away: true, lost: false });

    otherPlays = true;
    run(300);
    expect(awayNow()).toBe(false);
    expect(nameplateAlpha(pose.away)).toBe(1);
  });
});

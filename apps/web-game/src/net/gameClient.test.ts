import { fromBinary } from '@bufbuild/protobuf';
import { CastRejected_Reason, ClientMessageSchema, FishingMethod, FishingPhase, FishingResult_Outcome, JoinRejected_Reason, ProtocolVersion, WeatherKind } from '@ufj/game-protocol';
import { describe, expect, it, vi } from 'vitest';
import { loadZone, DEFAULT_ZONE_ID } from '../game/world/zone';
import { connectionText } from '../ui/connectionText';
import { GAME_DATA_SHA256 } from './gameDataVersion';
import { GameClient, RTT_SAMPLES, type ConnectionState, type FishingEvent, type GameClientOptions } from './gameClient';
import { encode, FakeServer } from './testing/fakeServer';
import { SimNetwork } from './testing/simNetwork';
import type { Transport, TransportHandlers } from './transport';

const zone = loadZone(DEFAULT_ZONE_ID);

function fakeServer(maxPlayers = 8) {
  return new FakeServer({ zone, tickRateHz: 30, maxPlayers });
}

function clientFor(net: SimNetwork, server: FakeServer, overrides: Partial<GameClientOptions> = {}) {
  return new GameClient({
    transport: net.transportTo(server),
    zoneId: zone.id,
    joinTimeoutMs: 6000,
    snapshotTimeoutMs: 5000,
    pingIntervalMs: 2000,
    housekeepingIntervalMs: 500,
    now: net.now,
    timers: net.timers,
    ...overrides,
  });
}

/** A transport the test drives by hand, to send frames no real server would. */
function manualTransport() {
  const link = {
    handlers: null as TransportHandlers | null,
    sent: [] as Uint8Array[],
    closed: 0,
    created: 0,
  };
  const factory = (handlers: TransportHandlers): Transport => {
    link.handlers = handlers;
    link.created++;
    return { send: (frame) => link.sent.push(frame), close: () => link.closed++ };
  };
  return { link, factory };
}

function manualClient(overrides: Partial<GameClientOptions> = {}) {
  const net = new SimNetwork();
  const { link, factory } = manualTransport();
  const client = new GameClient({
    transport: factory,
    zoneId: zone.id,
    joinTimeoutMs: 6000,
    snapshotTimeoutMs: 5000,
    pingIntervalMs: 2000,
    housekeepingIntervalMs: 500,
    now: net.now,
    timers: net.timers,
    ...overrides,
  });
  return { net, link, client };
}

const frame = (bytes: Uint8Array): ArrayBuffer => bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;

const selfState = { playerId: 7, x: 1, z: 6, yaw: 0, lastInputSeq: 0, moving: false, running: false };
const welcome = (patch: Record<string, unknown> = {}) =>
  frame(
    encode({
      case: 'welcome',
      value: {
        playerId: 7,
        zoneId: zone.id,
        tickRateHz: 30,
        maxPlayers: 8,
        serverTick: 100n,
        self: selfState,
        // Everyone in the session including the joiner, as game.proto says.
        players: [{ playerId: 7, displayName: 'Tester' }],
        ...patch,
      },
    }),
  );

function kinds(client: GameClient): ConnectionState['kind'][] {
  const seen: ConnectionState['kind'][] = [];
  client.subscribe(() => {
    const kind = client.getView().state.kind;
    if (seen.at(-1) !== kind) seen.push(kind);
  });
  return seen;
}

describe('GameClient joining', () => {
  it('starts idle and connects on request', () => {
    const net = new SimNetwork();
    const client = clientFor(net, fakeServer());
    expect(client.getView()).toEqual({ state: { kind: 'idle' }, playerCount: 0, rttMs: null });
    const seen = kinds(client);
    client.connect();
    expect(seen).toEqual(['connecting']);
  });

  it('sends JoinSession with the current protocol version and the zone as its first frame; no name, the account has one', () => {
    const { link, client } = manualClient();
    client.connect();
    expect(link.sent).toHaveLength(0); // nothing before the socket is open
    link.handlers!.open();
    expect(link.sent).toHaveLength(1);
    const payload = fromBinary(ClientMessageSchema, link.sent[0]!).payload;
    expect(payload.case).toBe('joinSession');
    expect(payload.value).toMatchObject({ protocolVersion: ProtocolVersion.V3, zoneId: zone.id, noTakeover: false });
    // V3 carries the hash of the game data this client was built with (docs/design/phase-7-game-data-version.md).
    expect(payload.case === 'joinSession' && payload.value.gameDataSha256).toBe(GAME_DATA_SHA256);
    expect(GAME_DATA_SHA256).toMatch(/^[0-9a-f]{64}$/);
    // The version sent is the highest one the generated enum knows.
    const versions = Object.values(ProtocolVersion).filter((v): v is number => typeof v === 'number');
    expect(ProtocolVersion.V3).toBe(Math.max(...versions));
    // An automatic reconnect asks not to take a seat that is being played.
    client.leave();
    client.connect({ noTakeover: true });
    link.handlers!.open();
    const again = fromBinary(ClientMessageSchema, link.sent.at(-1)!).payload;
    expect(again.case === 'joinSession' && again.value.noTakeover).toBe(true);
  });

  it('becomes joined on Welcome and reports the session', () => {
    const net = new SimNetwork();
    const server = fakeServer();
    const client = clientFor(net, server);
    const joined = vi.fn();
    client.onJoined = joined;
    const seen = kinds(client);
    client.connect();
    net.advance(10);
    expect(seen).toEqual(['connecting', 'joined']);
    expect(client.getView().state).toEqual({ kind: 'joined', playerId: 1, tickRateHz: 30, maxPlayers: 8 });
    expect(client.getView().playerCount).toBe(1);
    const spawn = zone.world.spawnPoints[0]!;
    expect(joined).toHaveBeenCalledWith({
      playerId: 1,
      tickRateHz: 30,
      self: { x: spawn.x, z: spawn.z, yaw: spawn.yaw, moving: false, running: false },
      resumed: false,
    });
  });

  it('sends the game data hash it is given instead of the built one (tests inject it)', () => {
    const other = 'ab'.repeat(32);
    const { link, client } = manualClient({ gameDataSha256: other });
    client.connect({ noTakeover: true });
    link.handlers!.open();
    const payload = fromBinary(ClientMessageSchema, link.sent[0]!).payload;
    expect(payload.case === 'joinSession' && payload.value).toMatchObject({ protocolVersion: ProtocolVersion.V3, gameDataSha256: other, noTakeover: true });
  });

  it('turns REASON_GAME_DATA_MISMATCH (6) into the neutral update sentence with Reload, not Retry', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(frame(encode({ case: 'joinRejected', value: { reason: JoinRejected_Reason.GAME_DATA_MISMATCH } })));
    link.handlers!.close(4000);
    const state = client.getView().state;
    expect(state).toEqual({ kind: 'rejected', reason: 'game-data-mismatch' });
    const text = connectionText(state);
    expect(text.message).toBe('The game was updated. Reload the page. If this message comes back, the server is still updating: wait a minute.');
    expect(text.canReload).toBe(true);
    expect(text.canRetry).toBe(false);
  });

  it.each([
    [JoinRejected_Reason.GAME_DATA_MISMATCH, 'game-data-mismatch'],
    [JoinRejected_Reason.SESSION_FULL, 'session-full'],
    [JoinRejected_Reason.PROTOCOL_VERSION, 'protocol-version'],
    [JoinRejected_Reason.UNKNOWN_ZONE, 'unknown-zone'],
    [JoinRejected_Reason.INVALID_NAME, 'invalid-name'],
    [JoinRejected_Reason.UNSPECIFIED, 'unspecified'],
    [99 as JoinRejected_Reason, 'unspecified'],
  ])('reports rejection reason %i as %s and closes the connection', (reason, expected) => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(frame(encode({ case: 'joinRejected', value: { reason } })));
    expect(client.getView().state).toEqual({ kind: 'rejected', reason: expected });
    expect(link.closed).toBe(1);
    // The close (code 4000) that follows a rejection does not turn it into "disconnected".
    link.handlers!.close(4000);
    expect(client.getView().state.kind).toBe('rejected');
  });

  it('is rejected by a full session, an unknown zone and an empty name end to end', () => {
    const net = new SimNetwork();
    const full = fakeServer(1);
    const first = clientFor(net, full);
    const second = clientFor(net, full);
    first.connect();
    net.advance(10);
    second.connect();
    net.advance(10);
    expect(second.getView().state).toEqual({ kind: 'rejected', reason: 'session-full' });
    expect(full.playerCount).toBe(1);

    const wrongZone = clientFor(net, fakeServer(), { zoneId: 'no_such_lake' });
    wrongZone.connect();
    net.advance(10);
    expect(wrongZone.getView().state).toEqual({ kind: 'rejected', reason: 'unknown-zone' });

    // The same account, joining again with no_takeover while its seat is played.
    const shared = fakeServer();
    const account = { userId: 'u1', displayName: 'Tester' };
    const playing = clientFor(net, shared, { transport: net.transportTo(shared, 0, account) });
    playing.connect();
    net.advance(10);
    const elsewhere = clientFor(net, shared, { transport: net.transportTo(shared, 0, account) });
    elsewhere.connect({ noTakeover: true });
    net.advance(10);
    expect(elsewhere.getView().state).toEqual({ kind: 'rejected', reason: 'already-playing' });
    expect(playing.getView().state.kind).toBe('joined');
  });

  it('reports a connection that closes before Welcome as connect-failed', () => {
    const net = new SimNetwork();
    const client = new GameClient({
      transport: net.transportTo(fakeServer(), null),
      zoneId: zone.id,
        joinTimeoutMs: 6000,
      snapshotTimeoutMs: 5000,
      pingIntervalMs: 2000,
      housekeepingIntervalMs: 500,
      now: net.now,
      timers: net.timers,
    });
    client.connect();
    net.advance(10);
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'connect-failed' });
    expect(net.activeIntervals).toBe(0);
  });

  it('reports a transport that cannot be created as connect-failed', () => {
    const net = new SimNetwork();
    const client = clientFor(net, fakeServer(), {
      transport: () => {
        throw new Error('blocked by policy');
      },
    });
    client.connect();
    expect(client.getView().state).toEqual({ kind: 'disconnected', reason: 'connect-failed', detail: 'blocked by policy', code: null });
  });

  it('explains the server closing an unjoined connection (4001) as a join timeout', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.close(4001);
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'join-timeout' });
  });

  it('gives up when the server never answers the join', () => {
    const { net, link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    net.advance(5900);
    expect(client.getView().state.kind).toBe('connecting');
    net.advance(700);
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'join-timeout' });
    expect(link.closed).toBe(1);
  });

  it.each([
    ['a tick rate of 0', { tickRateHz: 0 }],
    ['an absurd tick rate', { tickRateHz: 100000 }],
    ['no self state', { self: undefined }],
    ['a self state for another player', { self: { ...selfState, playerId: 8 } }],
    ['a non-finite position', { self: { ...selfState, x: Number.NaN } }],
    ['another zone', { zoneId: 'sea_01' }],
  ])('treats a Welcome with %s as a protocol error', (_name, patch) => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(welcome(patch));
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'protocol-error' });
    expect(link.closed).toBe(1);
  });
});

describe('GameClient with malformed frames', () => {
  it.each([
    ['garbage bytes', new Uint8Array([0xff, 0xff, 0xff, 0xff, 0x01]).buffer],
    ['a truncated message', frame(encode({ case: 'snapshot', value: { serverTick: 5n, players: [selfState] } })).slice(0, 9)],
    ['a text frame', '{"welcome":true}'],
  ])('disconnects with protocol-error on %s, before and after the join', (_name, bad) => {
    for (const joinFirst of [false, true]) {
      const { link, client } = manualClient();
      client.connect();
      link.handlers!.open();
      if (joinFirst) link.handlers!.message(welcome());
      link.handlers!.message(bad);
      expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'protocol-error' });
      expect(link.closed).toBe(1);
    }
  });

  it('ignores a message with no payload it knows, so newer servers do not break it', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(welcome());
    link.handlers!.message(new ArrayBuffer(0));
    // Field 15 does not exist in ServerMessage: tag (15 << 3 | 2), length 0.
    link.handlers!.message(new Uint8Array([0x7a, 0x00]).buffer);
    expect(client.getView().state.kind).toBe('joined');
  });

  it('treats a snapshot with a non-finite position as a protocol error', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(welcome());
    link.handlers!.message(frame(encode({ case: 'snapshot', value: { serverTick: 101n, players: [{ ...selfState, z: Infinity }] } })));
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'protocol-error' });
  });

  it('ignores everything but Welcome and JoinRejected before the join, and a second Welcome after it', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(frame(encode({ case: 'snapshot', value: { serverTick: 5n, players: [selfState] } })));
    link.handlers!.message(frame(encode({ case: 'pong', value: { clientTimeMs: 0n, serverTick: 5n } })));
    expect(client.getView().state.kind).toBe('connecting');
    expect(client.takeSelfUpdate()).toBeNull();
    link.handlers!.message(welcome());
    link.handlers!.message(welcome({ playerId: 9, self: { ...selfState, playerId: 9 } }));
    expect(client.getView().state).toMatchObject({ kind: 'joined', playerId: 7 });
    link.handlers!.message(frame(encode({ case: 'joinRejected', value: { reason: JoinRejected_Reason.SESSION_FULL } })));
    expect(client.getView().state.kind).toBe('joined');
  });
});

describe('GameClient while joined', () => {
  function joined() {
    const made = manualClient();
    made.client.connect();
    made.link.handlers!.open();
    made.link.handlers!.message(welcome());
    return made;
  }
  const snapshot = (serverTick: bigint, x: number, lastInputSeq: number) =>
    frame(encode({ case: 'snapshot', value: { serverTick, players: [{ ...selfState, x, lastInputSeq }, { ...selfState, playerId: 8, x: 50 }] } }));

  it('hands over only the newest state of the local player, once', () => {
    const { link, client } = joined();
    expect(client.takeSelfUpdate()).toBeNull();
    link.handlers!.message(snapshot(101n, 2, 3));
    link.handlers!.message(snapshot(102n, 3, 4));
    expect(client.takeSelfUpdate()).toEqual({
      state: { x: 3, z: 6, yaw: 0, moving: false, running: false },
      lastInputSeq: 4,
      serverTick: 102n,
    });
    expect(client.takeSelfUpdate()).toBeNull();
    expect(client.serverSelf?.state.x).toBe(3);
  });

  it('skips a snapshot that is not newer than the last one', () => {
    const { link, client } = joined();
    link.handlers!.message(snapshot(105n, 2, 3));
    client.takeSelfUpdate();
    link.handlers!.message(snapshot(105n, 9, 9));
    link.handlers!.message(snapshot(104n, 9, 9));
    expect(client.takeSelfUpdate()).toBeNull();
  });

  it('tracks who is in the session', () => {
    const { link, client } = joined();
    const views: number[] = [];
    client.subscribe(() => views.push(client.getView().playerCount));
    link.handlers!.message(
      frame(encode({ case: 'playerJoined', value: { player: { playerId: 8, displayName: 'Other' }, state: { ...selfState, playerId: 8 } } })),
    );
    expect(client.getView().playerCount).toBe(2);
    expect(client.players.get(8)?.displayName).toBe('Other');
    link.handlers!.message(snapshot(101n, 1, 0));
    expect(client.players.get(8)?.state?.x).toBe(50);
    link.handlers!.message(frame(encode({ case: 'playerLeft', value: { playerId: 8 } })));
    link.handlers!.message(frame(encode({ case: 'playerLeft', value: { playerId: 8 } })));
    expect(client.getView().playerCount).toBe(1);
    // One notification per real change; snapshots and the repeated PlayerLeft publish nothing.
    expect(views).toEqual([2, 1]);
  });

  it('sends PlayerMove with the fields of the input and nothing that is a result', () => {
    const { link, client } = joined();
    link.sent.length = 0;
    client.sendMove(12, { dirX: 0.5, dirZ: -0.25, run: true, yaw: 1.5 });
    const payload = fromBinary(ClientMessageSchema, link.sent[0]!).payload;
    expect(payload.case).toBe('playerMove');
    expect(payload.value).toMatchObject({ seq: 12, dirX: 0.5, dirZ: -0.25, run: true, yaw: 1.5 });
    expect(Object.keys(payload.value!).sort()).toEqual(['$typeName', 'dirX', 'dirZ', 'run', 'seq', 'yaw']);
  });

  it('sends no movement unless joined', () => {
    const { link, client } = manualClient();
    client.sendMove(1, { dirX: 1, dirZ: 0, run: false, yaw: 0 });
    client.connect();
    link.handlers!.open();
    client.sendMove(1, { dirX: 1, dirZ: 0, run: false, yaw: 0 });
    expect(link.sent.map((f) => fromBinary(ClientMessageSchema, f).payload.case)).toEqual(['joinSession']);
  });

  it('shows the smallest round trip of the last five pings, so one slow frame does not look like a slow network', () => {
    const net = new SimNetwork();
    const server = fakeServer();
    net.uplinkDelayMs = () => 30;
    let down = 45;
    net.downlinkDelayMs = () => down;
    const client = clientFor(net, server, { snapshotTimeoutMs: 600_000 });
    client.connect();
    net.advance(200);
    expect(client.getView().rttMs).toBe(75);
    // One Pong is held up (a long frame, a hiccup): the displayed value does not move.
    down = 300;
    net.advance(2400); // the second Ping leaves at 2.5 s and its Pong takes 300 ms to come back
    down = 45;
    const published: Array<number | null> = [];
    client.subscribe(() => published.push(client.getView().rttMs));
    net.advance(1000);
    expect(net.sentByClient.filter((f) => fromBinary(ClientMessageSchema, f).payload.case === 'ping')).toHaveLength(2);
    expect(client.getView().rttMs).toBe(75);
    expect(published).toEqual([]);
    // The link really gets slower: after five slow samples the value follows.
    down = 100;
    net.advance(2000 * RTT_SAMPLES + 1500);
    expect(client.getView().rttMs).toBe(130);
    // And it follows at once when the link gets faster.
    down = 20;
    net.advance(2500);
    expect(client.getView().rttMs).toBe(50);
  });

  it('reports a closed connection as disconnected', () => {
    const { net, link, client } = joined();
    link.handlers!.close();
    expect(client.getView()).toEqual({
      state: { kind: 'disconnected', reason: 'closed', detail: 'the server closed the connection', code: null },
      playerCount: 0,
      rttMs: null,
    });
    expect(net.activeIntervals).toBe(0);
  });

  it.each([
    [1000, 'closed'],
    [1001, 'server-shutdown'],
    [1007, 'refused-by-server'],
    [1008, 'refused-by-server'],
    [1009, 'refused-by-server'],
    [4002, 'slow-connection'],
    [4003, 'idle'],
    [4004, 'replaced'],
    [4005, 'logged-out'],
    [4006, 'seat-released'],
    [1006, 'closed'],
    [4999, 'closed'],
  ])('explains close code %i as %s', (code, reason) => {
    const { link, client } = joined();
    link.handlers!.close(code);
    const state = client.getView().state;
    expect(state).toMatchObject({ kind: 'disconnected', reason, code });
    expect(state.kind === 'disconnected' && state.detail).toContain(`close code ${code}`);
  });

  it('tells the fishing view about a resumed seat before anything else, and passes other players to onRemote', () => {
    const { link, client } = manualClient();
    const fishing: string[] = [];
    const remote: string[] = [];
    client.onFishing = (event) => fishing.push(event.kind);
    client.onRemote = (event) => remote.push(event.kind);
    const joinedInfo = vi.fn();
    client.onJoined = joinedInfo;
    client.connect();
    link.handlers!.open();
    link.handlers!.message(welcome({ resumed: true, players: [{ playerId: 7, displayName: 'Tester' }, { playerId: 9, displayName: 'Lan' }] }));
    expect(fishing).toEqual(['resumed']);
    expect(joinedInfo).toHaveBeenCalledWith(expect.objectContaining({ resumed: true }));
    expect(client.players.get(9)?.displayName).toBe('Lan');
    link.handlers!.message(frame(encode({ case: 'fishingResult', value: { playerId: 9, outcome: FishingResult_Outcome.LANDED } })));
    link.handlers!.message(frame(encode({ case: 'snapshot', value: { serverTick: 101n, players: [selfState, { ...selfState, playerId: 9, away: true }], fishing: [] } })));
    expect(fishing).toEqual(['resumed', 'snapshot']);
    expect(remote).toEqual(['roster', 'roster', 'result', 'snapshot']);
  });

  it('counts everyone the Welcome lists once, itself included', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(
      welcome({
        players: [
          { playerId: 3, displayName: 'Earlier' },
          { playerId: 7, displayName: 'Tester' },
          { playerId: 4, displayName: 'Bird' },
          // A repeated entry must not be counted twice.
          { playerId: 7, displayName: 'Tester' },
        ],
      }),
    );
    expect(client.getView().playerCount).toBe(3);
    expect(client.players.get(7)?.displayName).toBe('Tester');
    expect(client.players.get(7)?.state?.x).toBe(1);
    expect(client.players.get(3)?.displayName).toBe('Earlier');
  });

  it('still counts itself if a Welcome leaves the joiner out of the list', () => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(welcome({ players: [{ playerId: 3, displayName: 'Earlier' }] }));
    expect(client.getView().playerCount).toBe(2);
  });

  it('sees a second player join and counts both, end to end', () => {
    const net = new SimNetwork();
    const server = fakeServer();
    const first = clientFor(net, server);
    const second = clientFor(net, server);
    first.connect();
    net.advance(10);
    second.connect();
    net.advance(10);
    expect(first.getView().playerCount).toBe(2);
    expect(second.getView().playerCount).toBe(2);
    expect([...second.players.keys()].sort()).toEqual([1, 2]);
    second.leave();
    net.advance(10);
    expect(first.getView().playerCount).toBe(1);
  });

  it('reports a server that stops sending snapshots as a timeout', () => {
    const { net, link, client } = joined();
    net.advance(3000);
    link.handlers!.message(snapshot(101n, 1, 0));
    net.advance(4000);
    expect(client.getView().state.kind).toBe('joined');
    net.advance(1500);
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'timeout' });
    expect(link.closed).toBe(1);
  });

  it('does not mistake a stalled page for a silent server', () => {
    const net = new SimNetwork();
    const server = fakeServer();
    const client = clientFor(net, server);
    client.connect();
    net.advance(10);
    for (let i = 0; i < 30; i++) {
      server.step();
      net.advance(33);
    }
    expect(client.getView().state.kind).toBe('joined');
    // The page freezes for 8 s: no timer runs, no frame is delivered. The server went on.
    net.nowMs += 8000;
    // The page wakes up; the housekeeping timer is the first thing to run.
    net.advance(1);
    expect(client.getView().state.kind).toBe('joined');
    // Snapshots flow again: all is well.
    for (let i = 0; i < 30; i++) {
      server.step();
      net.advance(33);
    }
    expect(client.getView().state.kind).toBe('joined');
    // A server that really is silent is still noticed, 5 s after the page woke up.
    server.muteSnapshots = true;
    net.advance(4000);
    expect(client.getView().state.kind).toBe('joined');
    net.advance(1600);
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'timeout' });
  });

  it('counts inputs the server discarded: acknowledgements that advance faster than its ticks', () => {
    const { link, client } = joined();
    // Welcome was tick 100, seq 0. One input per tick is the most a server applies.
    link.handlers!.message(snapshot(101n, 1, 1));
    link.handlers!.message(snapshot(102n, 1, 2));
    expect(client.inputsDiscardedByServer).toBe(0);
    // Two snapshots handled between two frames must not look like a gap.
    link.handlers!.message(snapshot(105n, 1, 5));
    expect(client.inputsDiscardedByServer).toBe(0);
    // One tick later seq 12: six inputs were skipped unapplied.
    link.handlers!.message(snapshot(106n, 1, 12));
    expect(client.inputsDiscardedByServer).toBe(6);
    // Ticks without input do not count either way.
    link.handlers!.message(snapshot(110n, 1, 12));
    link.handlers!.message(snapshot(111n, 1, 14));
    expect(client.inputsDiscardedByServer).toBe(7);
  });

  it('times out when snapshots keep coming but none contains the local player', () => {
    const { net, link, client } = joined();
    let tick = 101n;
    const withoutSelf = () =>
      frame(encode({ case: 'snapshot', value: { serverTick: tick++, players: [{ ...selfState, playerId: 8, x: 50 }] } }));
    for (let elapsed = 0; elapsed < 4500; elapsed += 100) {
      net.advance(100);
      link.handlers!.message(withoutSelf());
    }
    expect(client.getView().state.kind).toBe('joined');
    for (let elapsed = 0; elapsed < 1500; elapsed += 100) {
      net.advance(100);
      link.handlers!.message(withoutSelf());
    }
    expect(client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'timeout' });
    expect(client.takeSelfUpdate()).toBeNull();
  });

  it('says plainly why a tab that stayed in the background was dropped (4003)', () => {
    const { link, client } = joined();
    link.handlers!.close(4003);
    const state = client.getView().state;
    expect(state).toMatchObject({ kind: 'disconnected', reason: 'idle' });
    expect(state.kind === 'disconnected' && state.detail).toContain('background');
    expect(connectionText(state).message).toMatch(/away.*freed your place.*Retry/);
  });

  it('ignores whatever an abandoned connection still delivers', () => {
    const { link, client } = joined();
    const old = link.handlers!;
    old.close();
    old.message(welcome());
    old.message(snapshot(200n, 5, 5));
    expect(client.getView().state.kind).toBe('disconnected');
    expect(client.takeSelfUpdate()).toBeNull();
  });

  it('retries with a fresh connection after a failure', () => {
    const { link, client } = joined();
    link.handlers!.close();
    client.connect();
    expect(link.created).toBe(2);
    expect(client.getView().state.kind).toBe('connecting');
    link.handlers!.open();
    link.handlers!.message(welcome());
    expect(client.getView().state.kind).toBe('joined');
    // connect() while connected is a no-op, not a second socket.
    client.connect();
    expect(link.created).toBe(2);
  });

  it('says goodbye and releases the socket and the timer on dispose', () => {
    const { net, link, client } = joined();
    link.sent.length = 0;
    client.dispose();
    expect(link.sent.map((f) => fromBinary(ClientMessageSchema, f).payload.case)).toEqual(['leaveSession']);
    expect(link.closed).toBe(1);
    expect(net.activeIntervals).toBe(0);
    expect(client.getView().state.kind).toBe('idle');
    expect(() => client.connect()).toThrow('disposed');
    client.dispose();
    expect(link.closed).toBe(1);
  });

  it('removes the player from the server when it leaves', () => {
    const net = new SimNetwork();
    const server = fakeServer();
    const client = clientFor(net, server);
    client.connect();
    net.advance(10);
    expect(server.playerCount).toBe(1);
    client.leave();
    net.advance(10);
    expect(server.playerCount).toBe(0);
  });
});

describe('GameClient fishing messages', () => {
  const snapshot = (serverTick: bigint, fishing: object[]) =>
    frame(encode({ case: 'snapshot', value: { serverTick, players: [selfState], fishing } }));
  function joined() {
    const made = manualClient();
    made.client.connect();
    made.link.handlers!.open();
    made.link.handlers!.message(welcome());
    const events: FishingEvent[] = [];
    made.client.onFishing = (event) => events.push(event);
    const sent = () => made.link.sent.map((bytes) => fromBinary(ClientMessageSchema, bytes).payload);
    return { ...made, events, sent };
  }

  it('sends the four requests with intent only, and none of them unless joined', () => {
    const { client, sent } = joined();
    const before = sent().length;
    client.sendCast(0.5, 0.75, FishingMethod.BOTTOM);
    client.sendCast(0.5, 0.75);
    client.sendStrike();
    client.sendReel(true, -2);
    client.sendRetrieve();
    const fishing = sent().slice(before);
    expect(fishing.map((payload) => payload.case)).toEqual(['castRequest', 'castRequest', 'strikeRequest', 'reelInput', 'retrieveRequest']);
    // `method` (Phase 6) is intent too, like the yaw: the chosen one goes with the cast.
    expect(fishing[0]?.value).toMatchObject({ yaw: 0.5, power: 0.75, method: FishingMethod.BOTTOM });
    expect(Object.keys(fishing[0]!.value!).filter((key) => !key.startsWith('$')).sort()).toEqual(['baitId', 'method', 'power', 'yaw']);
    // Without one it stays UNSPECIFIED, which the server reads as float; without a bait option the bait id is empty (the default bait).
    expect(fishing[1]?.value).toMatchObject({ method: 0, baitId: '' });
    fishing.splice(1, 1);
    expect(fishing[2]?.value).toMatchObject({ reeling: true, dragSteps: -2 });
    expect(Object.keys(fishing[2]!.value!).filter((key) => !key.startsWith('$')).sort()).toEqual(['dragSteps', 'reeling']);

    const offline = manualClient();
    offline.client.sendCast(0, 1);
    offline.client.sendStrike();
    offline.client.sendReel(true, 1);
    offline.client.sendRetrieve();
    expect(offline.link.sent).toHaveLength(0);
  });

  it('sends the bait id of its options with every cast (the dev ?bait= probe), and only with casts', () => {
    const made = manualClient({ baitId: 'corn' });
    made.client.connect();
    made.link.handlers!.open();
    made.link.handlers!.message(welcome());
    const sent = () => made.link.sent.map((bytes) => fromBinary(ClientMessageSchema, bytes).payload);
    const before = sent().length;
    made.client.sendCast(0.5, 0.5);
    made.client.sendCast(0.25, 0.75, FishingMethod.FLOAT);
    made.client.sendStrike();
    const out = sent().slice(before);
    expect(out[0]).toMatchObject({ case: 'castRequest', value: { baitId: 'corn', yaw: 0.5 } });
    expect(out[1]).toMatchObject({ case: 'castRequest', value: { baitId: 'corn', method: FishingMethod.FLOAT } });
    expect(out[2]?.case).toBe('strikeRequest');
  });

  it('passes on the local player’s fishing entry of each snapshot, or null when there is none', () => {
    const { link, events } = joined();
    link.handlers!.message(snapshot(101n, []));
    link.handlers!.message(snapshot(102n, [{ playerId: 9, phase: FishingPhase.FIGHTING, tensionN: 30 }, { playerId: 7, phase: FishingPhase.BITING, floatX: 2, floatZ: 30, floatDy: -0.05 }]));
    expect(events).toHaveLength(2);
    expect(events[0]).toMatchObject({ kind: 'snapshot', serverTick: 101, self: null });
    expect(events[1]).toMatchObject({ kind: 'snapshot', serverTick: 102 });
    const self = events[1]?.kind === 'snapshot' ? events[1].self : null;
    expect(self).toMatchObject({ playerId: 7, phase: FishingPhase.BITING, floatZ: 30 });
    expect(self?.floatDy).toBeCloseTo(-0.05, 6);
    // An older or repeated snapshot is not passed on at all.
    link.handlers!.message(snapshot(102n, [{ playerId: 7, phase: FishingPhase.FIGHTING }]));
    link.handlers!.message(snapshot(90n, []));
    expect(events).toHaveLength(2);
  });

  it('passes on bite signals and results of the local player only, and every cast rejection', () => {
    const { link, events } = joined();
    link.handlers!.message(frame(encode({ case: 'biteSignal', value: { playerId: 9, startTick: 300n } })));
    link.handlers!.message(frame(encode({ case: 'fishingResult', value: { playerId: 9, outcome: FishingResult_Outcome.LANDED, speciesId: 'tilapia', weightG: 500 } })));
    expect(events).toEqual([]);
    link.handlers!.message(frame(encode({ case: 'biteSignal', value: { playerId: 7, startTick: 300n } })));
    link.handlers!.message(frame(encode({ case: 'fishingResult', value: { playerId: 7, outcome: FishingResult_Outcome.HOOK_LOST, speciesId: 'tilapia' } })));
    link.handlers!.message(frame(encode({ case: 'castRejected', value: { reason: CastRejected_Reason.INVALID_INPUT } })));
    expect(events.map((event) => event.kind)).toEqual(['bite', 'result', 'cast-rejected']);
    expect(events[0]?.kind === 'bite' && events[0].signal.startTick).toBe(300n);
    expect(events[2]).toEqual({ kind: 'cast-rejected', reason: CastRejected_Reason.INVALID_INPUT });
  });

  it('passes CatchNews on as a fishing event, and a trophy of another player only to the lake board', () => {
    const { link, client, events } = joined();
    const remote: string[] = [];
    client.onRemote = (event) => remote.push(event.kind);
    link.handlers!.message(
      frame(encode({ case: 'fishingResult', value: { playerId: 9, outcome: FishingResult_Outcome.LANDED, speciesId: 'grass_carp', weightG: 6900, weightClass: 'trophy' } })),
    );
    expect(events).toEqual([]);
    expect(remote).toEqual(['result']);
    link.handlers!.message(frame(encode({ case: 'catchNews', value: { speciesId: 'tilapia', weightG: 880, newStamps: ['first_tilapia'], catchTick: 77n } })));
    expect(events).toHaveLength(1);
    expect(events[0]?.kind === 'news' && events[0].news).toMatchObject({ speciesId: 'tilapia', weightG: 880, newStamps: ['first_tilapia'], catchTick: 77n });
  });

  it('ignores fishing messages before the join', () => {
    const { link, client } = manualClient();
    const events: FishingEvent[] = [];
    client.onFishing = (event) => events.push(event);
    client.connect();
    link.handlers!.open();
    link.handlers!.message(frame(encode({ case: 'castRejected', value: { reason: CastRejected_Reason.MOVING } })));
    link.handlers!.message(frame(encode({ case: 'biteSignal', value: { playerId: 7, startTick: 1n } })));
    link.handlers!.message(frame(encode({ case: 'fishingResult', value: { playerId: 7, outcome: FishingResult_Outcome.LANDED } })));
    link.handlers!.message(snapshot(5n, [{ playerId: 7, phase: FishingPhase.WAITING }]));
    expect(events).toEqual([]);
    expect(client.getView().state.kind).toBe('connecting');
  });

  const bad: Array<[string, object]> = [
    ['NaN tension', { tensionN: Number.NaN }],
    ['infinite fish position', { fishX: Number.POSITIVE_INFINITY }],
    ['a float position of 1e30 m', { floatZ: 1e30 }],
    ['a huge breaking strength', { breakN: 3e38 }],
    ['NaN drag', { dragN: Number.NaN }],
    ['negative-infinite line out', { lineOutM: Number.NEGATIVE_INFINITY }],
    ['a NaN float dip', { floatDy: Number.NaN }],
    ['a float 500 m to the side', { floatDx: 500 }],
    ['an infinite tilt', { floatTilt: Number.POSITIVE_INFINITY }],
    ['a huge slip speed', { slipSpeedMs: 1e12 }],
  ];
  for (const [what, patch] of bad) {
    it(`treats a fishing state with ${what} as a protocol error, like a bad position`, () => {
      const { link, client, events } = joined();
      link.handlers!.message(snapshot(101n, [{ playerId: 7, phase: FishingPhase.FIGHTING, floatX: 1, floatZ: 30, tensionN: 10, breakN: 40, ...patch }]));
      const state = client.getView().state;
      expect(state.kind).toBe('disconnected');
      expect(state.kind === 'disconnected' && state.reason).toBe('protocol-error');
      expect(events).toEqual([]);
      expect(link.closed).toBe(1);
    });
  }

  it('applies the same check to another player’s fishing state', () => {
    const { link, client } = joined();
    link.handlers!.message(snapshot(101n, [{ playerId: 9, phase: FishingPhase.FIGHTING, tensionN: Number.NaN }]));
    expect(client.getView().state.kind).toBe('disconnected');
  });

  it('accepts ordinary and extreme-but-sane values', () => {
    const { link, client, events } = joined();
    link.handlers!.message(snapshot(101n, [{ playerId: 7, phase: FishingPhase.FIGHTING, floatX: -70, floatZ: 110, fishX: 12, fishZ: 80, tensionN: 0, breakN: 0, lineOutM: 50, spoolCapacityM: 50, slipSpeedMs: 12, floatDy: -0.3, floatDx: 2, floatTilt: 1 }]));
    expect(client.getView().state.kind).toBe('joined');
    expect(events).toHaveLength(1);
  });

  it('passes surface signs on only while joined, and a sign it cannot use never ends the connection', () => {
    const { link, client } = joined();
    const signs: Array<{ x: number; kind: number }> = [];
    client.onSurfaceSign = (sign) => signs.push({ x: sign.x, kind: sign.kind });
    const signFrame = (value: object) => frame(encode({ case: 'surfaceSign', value }));
    link.handlers!.message(signFrame({ x: 3, z: 30, kind: 2, intensity: 0.6, tick: 200n }));
    link.handlers!.message(signFrame({ x: Number.NaN, z: 1e30, kind: 77, intensity: Number.POSITIVE_INFINITY }));
    expect(signs).toHaveLength(2);
    expect(signs[0]).toEqual({ x: 3, kind: 2 });
    expect(client.getView().state.kind).toBe('joined');

    const before = manualClient();
    const early: unknown[] = [];
    before.client.onSurfaceSign = (sign) => early.push(sign);
    before.client.connect();
    before.link.handlers!.open();
    before.link.handlers!.message(signFrame({ x: 3, z: 30, kind: 2, intensity: 0.6 }));
    expect(early).toEqual([]);

    client.leave();
    link.handlers!.message(signFrame({ x: 3, z: 30, kind: 1, intensity: 0.6 }));
    expect(signs).toHaveLength(2);
    client.dispose();
    expect(client.onSurfaceSign).toBeNull();
  });

  it('stops passing fishing messages on after dispose', () => {
    const { client } = joined();
    client.dispose();
    expect(client.onFishing).toBeNull();
  });
});

describe('GameClient time of day and weather (Phase 6)', () => {
  const join = (patch: Record<string, unknown> = {}) => {
    const { link, client } = manualClient();
    client.connect();
    link.handlers!.open();
    link.handlers!.message(welcome(patch));
    return { link, client };
  };
  const noon = 0.34;

  it('draws noon and a clear sky when Welcome has no clock or weather (an older server)', () => {
    const { client } = join();
    expect(client.getView().state.kind).toBe('joined');
    expect(client.world.clock.hasClock).toBe(false);
    expect(client.world.clock.dayFrac(500, noon)).toBe(noon);
    expect(client.world.weather.kind).toBe('clear');
  });

  it('takes the clock and weather of Welcome', () => {
    const { client } = join({
      worldClock: { refTick: 100n, dayPhaseTicks: 36000, dayTicks: 72000 },
      weather: { kind: WeatherKind.RAIN, intensity: 0.6, sinceTick: 90n, blendTicks: 30, fromKind: WeatherKind.OVERCAST, fromIntensity: 0 },
    });
    expect(client.world.clock.dayFrac(100, noon)).toBeCloseTo(0.5);
    expect(client.world.clock.dayFrac(100 + 7200, noon)).toBeCloseTo(0.6);
    expect(client.world.weather).toMatchObject({ kind: 'rain', fromKind: 'overcast', sinceTick: 90, blendTicks: 30 });
    expect(client.world.weather.intensity).toBeCloseTo(0.6);
  });

  it('refuses a Welcome whose day is 0 ticks long, and a WorldClock frame like it', () => {
    const first = join({ worldClock: { refTick: 100n, dayPhaseTicks: 0, dayTicks: 0 } });
    expect(first.client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'protocol-error' });
    const second = join({ worldClock: { refTick: 100n, dayPhaseTicks: 0, dayTicks: 1000 } });
    second.link.handlers!.message(frame(encode({ case: 'worldClock', value: { refTick: 200n, dayPhaseTicks: 0, dayTicks: 0 } })));
    expect(second.client.getView().state).toMatchObject({ kind: 'disconnected', reason: 'protocol-error' });
  });

  it('follows a re-anchored clock from its ref_tick, and a weather change at once', () => {
    const { link, client } = join({ worldClock: { refTick: 100n, dayPhaseTicks: 0, dayTicks: 1000 } });
    link.handlers!.message(frame(encode({ case: 'worldClock', value: { refTick: 300n, dayPhaseTicks: 210, dayTicks: 1000 } })));
    expect(client.world.clockFrames).toBe(1);
    expect(client.world.clock.dayFrac(250, noon)).toBeCloseTo(0.15);
    expect(client.world.clock.dayFrac(300, noon)).toBeCloseTo(0.21);
    link.handlers!.message(frame(encode({ case: 'weatherChanged', value: { state: { kind: WeatherKind.OVERCAST, sinceTick: 310n, blendTicks: 0 } } })));
    expect(client.world.weather.kind).toBe('overcast');
    // A WeatherChanged without a state changes nothing.
    link.handlers!.message(frame(encode({ case: 'weatherChanged', value: {} })));
    expect(client.world.weather.kind).toBe('overcast');
    expect(client.getView().state.kind).toBe('joined');
  });

  it('gets the fake server’s clock and weather end to end, in Welcome and when they change', () => {
    const net = new SimNetwork();
    const server = fakeServer();
    server.setDayFrac(0.25, 1200);
    server.setWeather(WeatherKind.CLEAR);
    const client = clientFor(net, server);
    client.connect();
    for (let i = 0; i < 20; i++) {
      server.step();
      net.advance(1000 / 30);
    }
    expect(client.getView().state.kind).toBe('joined');
    expect(client.world.clock.hasClock).toBe(true);
    const tick = Number(server.serverTick);
    expect(client.world.clock.dayFrac(tick, noon)).toBeCloseTo(server.dayFrac() ?? -1, 2);
    server.setWeather(WeatherKind.RAIN, 0.9, 30);
    server.setDayFrac(0.8);
    for (let i = 0; i < 5; i++) {
      server.step();
      net.advance(1000 / 30);
    }
    expect(client.world.weather).toMatchObject({ kind: 'rain', fromKind: 'clear', blendTicks: 30 });
    expect(client.world.clock.dayFrac(Number(server.serverTick), noon)).toBeCloseTo(server.dayFrac() ?? -1, 2);
  });
});

// Taps the game socket of a page and decodes its frames with a small protobuf reader that
// knows only the field numbers of game.proto; it does not go through the client's own
// decoding. Install with page.evaluateOnNewDocument(installWireTap) before the game loads;
// read window.__wire. The function must stay self-contained: it is serialized into the page.
//
// Moved out of fishing-real.mjs (Phase 4) and extended, additively, with what a second
// player sees of the first: every player's PlayerState (with `away`, field 8) and
// FishingState, every FishingResult, Welcome.resumed (field 8) and socket close codes.

/** Runs in the page before any script: taps the game socket and decodes its frames. */
export function installWireTap() {
  const wire = {
    selfId: 0,
    tickRate: 0,
    lastTick: 0,
    /** Phase changes, server events and fishing requests, in arrival order. */
    events: [],
    /** Own fishing state of the newest snapshot, or null. */
    fishing: null,
    self: null,
    /** [pageMs, tick, dy, dx, tilt] of every snapshot in WAITING or BITING with a non-zero pose (and the first zero after). */
    floatWire: [],
    /** [pageMs, phase, dy, dx, tilt] of every rendered frame whose float pose differs from the frame before. */
    floatDrawn: [],
    /** Messages sent per second of page time: { second: { kind: count } }. */
    sentPerSecond: {},
    /** Fishing requests sent between two snapshots, at most. */
    maxFishingSendsBetweenSnapshots: 0,
    fishingSendsSinceSnapshot: 0,
    /** Ticks in which the own position changed while a fishing entry was present. */
    movedWhileFishing: [],
    /** Directional PlayerMove sent while the newest snapshot had a fishing entry. */
    directionalMovesWhileFishing: 0,
    /** Every SurfaceSign received: where, what, and how far from the player and from the float. */
    signs: [],
    snapshots: 0,
    snapshotGaps: 0,
    frames: 0,
    pendingOrder: [],
    // ---- Phase 4 additions (other players, resume, close codes)
    /** Newest PlayerState and FishingState of every player in the snapshot, self included: { [id]: { state, fishing, tick } }. */
    players: {},
    /** Set by the caller to a player id: every snapshot appends one sample of that player to `watch`. */
    watchId: 0,
    /** [pageMs, tick, phase, phaseTicks, fishX, fishZ, tensionN, lineOutM, reelSpeed, slipSpeed, wearing, away, x, z] of `watchId`; phase 0 = no fishing entry. */
    watch: [],
    /** Every FishingResult received, for any player: { t, tick, playerId, outcome, speciesId, weightG }. */
    results: [],
    /** Every Welcome: { t, tick, playerId, resumed }. */
    welcomes: [],
    /** Every game socket close: { t, code, reason, wasClean }. */
    closes: [],
    /** Messages sent since the page loaded, by kind. */
    sentTotals: {},
    /** seq of the newest PlayerMove sent (compare with self.lastInputSeq, the server's acknowledgement). */
    lastMoveSeq: 0,
    // ---- Phase 6 additions (world clock and weather)
    /** Every WorldClock seen, in Welcome.world_clock or as its own message: { t, via, refTick, dayPhaseTicks, dayTicks }. */
    worldClocks: [],
    /** Every WeatherState seen, in Welcome.weather or WeatherChanged: { t, via, kind, intensity, sinceTick, blendTicks, fromKind, fromIntensity } (kind 1 clear, 2 overcast, 3 rain). */
    weather: [],
    /** Date.now() when this document's tap was installed: changes when the page reloads. */
    loadedAt: Date.now(),
  };
  window.__wire = wire;

  const read = (bytes) => {
    const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
    const fields = {};
    let at = 0;
    const varint = () => {
      let result = 0;
      let shift = 0;
      for (;;) {
        const byte = bytes[at++];
        result += (byte & 0x7f) * 2 ** shift;
        if ((byte & 0x80) === 0) return result;
        shift += 7;
      }
    };
    while (at < bytes.length) {
      const key = varint();
      const field = Math.floor(key / 8);
      const type = key & 7;
      let value;
      if (type === 0) value = varint();
      else if (type === 5) {
        value = view.getFloat32(at, true);
        at += 4;
      } else if (type === 1) {
        value = view.getFloat64(at, true);
        at += 8;
      } else if (type === 2) {
        const length = varint();
        value = bytes.subarray(at, at + length);
        at += length;
      } else throw new Error(`wire type ${type}`);
      (fields[field] ??= []).push(value);
    }
    return fields;
  };
  const one = (fields, field, fallback = 0) => (fields[field] ? fields[field][0] : fallback);
  const text = (bytes) => new TextDecoder().decode(bytes);

  const fishingOf = (bytes) => {
    const f = read(bytes);
    return {
      playerId: one(f, 1),
      phase: one(f, 2),
      phaseTicks: one(f, 3),
      floatX: one(f, 4),
      floatZ: one(f, 5),
      dragN: one(f, 6),
      reeling: one(f, 7) === 1,
      fishX: one(f, 8),
      fishZ: one(f, 9),
      tensionN: one(f, 10),
      breakN: one(f, 11),
      lineOutM: one(f, 12),
      spoolM: one(f, 13),
      slip: one(f, 14),
      reel: one(f, 15),
      wearing: one(f, 16) === 1,
      exhausted: one(f, 17) === 1,
      thrashing: one(f, 18) === 1,
      dy: one(f, 19),
      dx: one(f, 20),
      tilt: one(f, 21),
    };
  };

  const clockOf = (bytes, now, via) => {
    const c = read(bytes);
    wire.worldClocks.push({ t: now, via, refTick: one(c, 1), dayPhaseTicks: one(c, 2), dayTicks: one(c, 3) });
  };
  const weatherOf = (bytes, now, via) => {
    const w = read(bytes);
    wire.weather.push({ t: now, via, kind: one(w, 1), intensity: one(w, 2), sinceTick: one(w, 3), blendTicks: one(w, 4), fromKind: one(w, 5), fromIntensity: one(w, 6) });
  };

  const onServerFrame = (data) => {
    const now = performance.now();
    const message = read(new Uint8Array(data));
    if (message[12]) return void clockOf(message[12][0], now, 'WorldClock');
    if (message[13]) {
      const changed = read(message[13][0]);
      if (changed[1]) weatherOf(changed[1][0], now, 'WeatherChanged');
      else wire.weather.push({ t: now, via: 'WeatherChanged', empty: true });
      return;
    }
    if (message[1]) {
      const welcome = read(message[1][0]);
      if (welcome[9]) clockOf(welcome[9][0], now, 'Welcome');
      if (welcome[10]) weatherOf(welcome[10][0], now, 'Welcome');
      wire.selfId = one(welcome, 1);
      wire.tickRate = one(welcome, 3);
      wire.events.push({ t: now, kind: 'welcome', tick: one(welcome, 5), selfId: wire.selfId, tickRate: wire.tickRate });
      wire.welcomes.push({ t: now, tick: one(welcome, 5), playerId: wire.selfId, resumed: one(welcome, 8) === 1 });
      return;
    }
    if (message[3]) {
      const snapshot = read(message[3][0]);
      const tick = one(snapshot, 1);
      wire.snapshots++;
      if (wire.lastTick && tick !== wire.lastTick + 1) wire.snapshotGaps++;
      let self = null;
      for (const raw of snapshot[2] ?? []) {
        const p = read(raw);
        if (one(p, 1) === wire.selfId) self = { x: one(p, 2), z: one(p, 3), yaw: one(p, 4), lastInputSeq: one(p, 5), moving: one(p, 6) === 1 };
        const id = one(p, 1);
        (wire.players[id] ??= { state: null, fishing: null, tick: 0 }).state = { x: one(p, 2), z: one(p, 3), yaw: one(p, 4), moving: one(p, 6) === 1, running: one(p, 7) === 1, away: one(p, 8) === 1 };
        wire.players[id].tick = tick;
        wire.players[id].fishing = null;
      }
      for (const id of Object.keys(wire.players)) if (wire.players[id].tick !== tick) delete wire.players[id];
      let fishing = null;
      for (const raw of snapshot[3] ?? []) {
        const state = fishingOf(raw);
        if (state.playerId === wire.selfId) fishing = state;
        if (wire.players[state.playerId]) wire.players[state.playerId].fishing = state;
      }
      if (wire.watchId && wire.players[wire.watchId]) {
        const w = wire.players[wire.watchId];
        const f = w.fishing;
        wire.watch.push([now, tick, f ? f.phase : 0, f ? f.phaseTicks : 0, f ? f.fishX : 0, f ? f.fishZ : 0, f ? f.tensionN : 0, f ? f.lineOutM : 0, f ? f.reel : 0, f ? f.slip : 0, f ? f.wearing : false, w.state.away, w.state.x, w.state.z]);
      }
      const before = wire.fishing;
      const fromPhase = before ? before.phase : 0;
      const toPhase = fishing ? fishing.phase : 0;
      if (fromPhase !== toPhase) {
        wire.events.push({
          t: now,
          kind: 'phase',
          tick,
          from: fromPhase,
          to: toPhase,
          phaseTicks: fishing ? fishing.phaseTicks : null,
          lastPhaseTicks: before ? before.phaseTicks : null,
          dragN: fishing ? fishing.dragN : null,
          reeling: fishing ? fishing.reeling : null,
          lastDragN: before ? before.dragN : null,
          lastReeling: before ? before.reeling : null,
          float: fishing ? [fishing.floatX, fishing.floatZ] : null,
          self,
        });
      }
      // Was each event of this tick delivered before the snapshot that shows what it explains?
      for (const pending of wire.pendingOrder) {
        pending.nextSnapshotTick = tick;
        pending.nextSnapshotPhase = toPhase;
      }
      wire.pendingOrder.length = 0;
      if (fishing && (fishing.phase === 2 || fishing.phase === 3)) {
        const last = wire.floatWire[wire.floatWire.length - 1];
        const moved = fishing.dy !== 0 || fishing.dx !== 0 || fishing.tilt !== 0;
        if (moved || (last && (last[2] !== 0 || last[3] !== 0 || last[4] !== 0))) wire.floatWire.push([now, tick, fishing.dy, fishing.dx, fishing.tilt]);
      }
      if (before && fishing && self && wire.self && (self.x !== wire.self.x || self.z !== wire.self.z)) wire.movedWhileFishing.push(tick);
      wire.maxFishingSendsBetweenSnapshots = Math.max(wire.maxFishingSendsBetweenSnapshots, wire.fishingSendsSinceSnapshot);
      wire.fishingSendsSinceSnapshot = 0;
      wire.fishing = fishing;
      wire.self = self;
      wire.lastTick = tick;
      return;
    }
    const order = (event) => {
      event.afterSnapshotTick = wire.lastTick;
      event.phaseBefore = wire.fishing ? wire.fishing.phase : 0;
      wire.events.push(event);
      wire.pendingOrder.push(event);
    };
    if (message[10]) {
      const sign = read(message[10][0]);
      const x = one(sign, 1);
      const z = one(sign, 2);
      const entry = {
        t: now,
        kind: 'sign',
        signKind: one(sign, 3),
        x,
        z,
        intensity: one(sign, 4),
        tick: one(sign, 5),
        afterSnapshotTick: wire.lastTick,
        phase: wire.fishing ? wire.fishing.phase : 0,
        toPlayerM: wire.self ? Math.hypot(x - wire.self.x, z - wire.self.z) : null,
        // Only while a float is on the water.
        toFloatM: wire.fishing && wire.fishing.phase >= 2 ? Math.hypot(x - wire.fishing.floatX, z - wire.fishing.floatZ) : null,
      };
      wire.signs.push(entry);
      wire.events.push(entry);
    }
    if (message[7]) order({ t: now, kind: 'castRejected', reason: one(read(message[7][0]), 1) });
    if (message[8]) {
      const bite = read(message[8][0]);
      if (one(bite, 1) === wire.selfId) order({ t: now, kind: 'bite', startTick: one(bite, 2), extraFields: Object.keys(bite).filter((key) => key !== '1' && key !== '2') });
    }
    if (message[9]) {
      const result = read(message[9][0]);
      // Field 8, missed_species_id (Phase 6): only ever in the owner's own copy of a miss.
      wire.results.push({ t: now, tick: wire.lastTick, playerId: one(result, 1), outcome: one(result, 2), speciesId: result[3] ? text(result[3][0]) : '', weightG: one(result, 4), missedSpeciesId: result[8] ? text(result[8][0]) : '' });
      if (one(result, 1) === wire.selfId) {
        order({
          t: now,
          kind: 'result',
          outcome: one(result, 2),
          speciesId: result[3] ? text(result[3][0]) : '',
          missedSpeciesId: result[8] ? text(result[8][0]) : '',
          weightG: one(result, 4),
          breakCause: one(result, 5),
          fightTicks: one(result, 6),
          lastState: wire.fishing,
          // Phase 6: the period the client draws when the result arrives (null before the debug hook exists).
          drawnPeriod: window.__ufjDebug?.sky?.()?.period ?? null,
          drawnDayFrac: window.__ufjDebug?.sky?.()?.dayFrac ?? null,
        });
      }
    }
  };

  const onClientFrame = (data) => {
    const now = performance.now();
    const message = read(new Uint8Array(data));
    const kinds = { 1: 'join', 2: 'move', 3: 'leave', 4: 'ping', 5: 'cast', 6: 'strike', 7: 'reel', 8: 'retrieve' };
    const field = Object.keys(message)[0];
    const kind = kinds[field] ?? `field${field}`;
    const second = Math.floor(now / 1000);
    wire.sentTotals[kind] = (wire.sentTotals[kind] ?? 0) + 1;
    const bucket = (wire.sentPerSecond[second] ??= {});
    bucket[kind] = (bucket[kind] ?? 0) + 1;
    if (kind === 'move') {
      const move = read(message[2][0]);
      wire.lastMoveSeq = one(move, 1);
      if (move[2] || move[3]) {
        bucket.moveWithDirection = (bucket.moveWithDirection ?? 0) + 1;
        if (wire.fishing) wire.directionalMovesWhileFishing++;
        wire.lastDirectionalMoveAt = now;
        wire.lastDirectionalMoveTick = wire.lastTick;
        wire.stillMovesSince = 0;
      } else {
        wire.stillMovesSince = (wire.stillMovesSince ?? 0) + 1;
      }
      return;
    }
    if (kind === 'cast' || kind === 'strike' || kind === 'reel' || kind === 'retrieve') {
      wire.fishingSendsSinceSnapshot++;
      const body = read(message[field][0]);
      const event = { t: now, kind: `send:${kind}`, afterSnapshotTick: wire.lastTick, phaseBefore: wire.fishing ? wire.fishing.phase : 0 };
      if (kind === 'cast') {
        Object.assign(event, {
          yaw: one(body, 1),
          power: one(body, 2),
          // CastRequest.bait_id (field 4, Phase 6 bait probe): '' when absent.
          baitId: body[4] ? new TextDecoder().decode(body[4][0]) : '',
          stillMovesBefore: wire.stillMovesSince ?? null,
          msSinceDirectionalMove: wire.lastDirectionalMoveAt ? Math.round(now - wire.lastDirectionalMoveAt) : null,
          ticksSinceDirectionalMove: wire.lastDirectionalMoveTick ? wire.lastTick - wire.lastDirectionalMoveTick : null,
        });
      }
      if (kind === 'reel') {
        const raw = one(body, 2);
        Object.assign(event, { reeling: one(body, 1) === 1, dragSteps: raw % 2 === 0 ? raw / 2 : -(raw + 1) / 2 });
      }
      wire.events.push(event);
    }
  };

  const NativeWebSocket = window.WebSocket;
  window.WebSocket = class extends NativeWebSocket {
    constructor(target, protocols) {
      super(target, protocols);
      if (new URL(String(target), location.href).pathname !== '/ws') return;
      this.addEventListener('close', (event) => wire.closes.push({ t: performance.now(), code: event.code, reason: event.reason, wasClean: event.wasClean }));
      this.addEventListener('message', (event) => {
        try {
          if (event.data instanceof ArrayBuffer) onServerFrame(event.data);
        } catch (error) {
          wire.events.push({ t: performance.now(), kind: 'tap-error', message: String(error) });
        }
      });
      const send = this.send.bind(this);
      this.send = (data) => {
        try {
          onClientFrame(data instanceof ArrayBuffer ? data : data.buffer.slice(data.byteOffset, data.byteOffset + data.byteLength));
        } catch (error) {
          wire.events.push({ t: performance.now(), kind: 'tap-error', message: String(error) });
        }
        send(data);
      };
    }
  };

  // What the client draws, once per rendered frame. This callback was registered before the
  // game's own, so it runs first in every frame: what it reads is the pose the game computed in
  // the PREVIOUS frame, and it is stamped with that frame's time.
  let last = '';
  let previousFrameAt = 0;
  const frame = (now) => {
    wire.frames++;
    const sample = window.__ufjDebug?.floatSample?.();
    if (sample && (sample[0] === 2 || sample[0] === 3)) {
      const key = sample.join(',');
      if (key !== last) {
        last = key;
        wire.floatDrawn.push([previousFrameAt, ...sample]);
      }
    }
    previousFrameAt = now;
    requestAnimationFrame(frame);
  };
  requestAnimationFrame(frame);
}

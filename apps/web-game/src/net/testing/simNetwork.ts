import type { TransportFactory, TransportHandlers } from '../transport';
import type { FakeAccount, FakeConnection, FakeServer } from './fakeServer';

/**
 * Virtual time and a delayed, ordered link between a GameClient and a FakeServer.
 * Like a WebSocket over TCP it never reorders frames in one direction: a frame held
 * up by jitter also holds up the ones behind it.
 */
export class SimNetwork {
  nowMs = 0;
  /** One-way delay in milliseconds, asked per frame. */
  uplinkDelayMs: () => number = () => 0;
  downlinkDelayMs: () => number = () => 0;
  /** While true, frames from the server are thrown away instead of delivered. */
  dropDownlink = false;
  /** While true, frames from the client are thrown away instead of delivered (a connection gone silent). */
  dropUplink = false;
  /** Frames the client sent, for assertions. */
  readonly sentByClient: Uint8Array[] = [];

  private readonly events: Array<{ atMs: number; order: number; run: () => void }> = [];
  private order = 0;
  private lastUplinkAt = 0;
  private lastDownlinkAt = 0;
  private readonly intervals = new Map<number, { everyMs: number; nextMs: number; callback: () => void }>();
  private nextIntervalId = 1;

  readonly now = (): number => this.nowMs;

  /** Timers on virtual time, for GameClient. */
  readonly timers = {
    setInterval: (callback: () => void, ms: number): unknown => {
      const id = this.nextIntervalId++;
      this.intervals.set(id, { everyMs: ms, nextMs: this.nowMs + ms, callback });
      return id;
    },
    clearInterval: (handle: unknown): void => {
      this.intervals.delete(handle as number);
    },
  };

  get activeIntervals(): number {
    return this.intervals.size;
  }

  /** Moves time forward and runs everything that became due, in order. */
  advance(ms: number): void {
    const until = this.nowMs + ms;
    for (;;) {
      let next: { atMs: number; run: () => void } | null = null;
      let index = -1;
      for (let i = 0; i < this.events.length; i++) {
        const event = this.events[i];
        if (!event || event.atMs > until) continue;
        const best = index >= 0 ? this.events[index] : undefined;
        if (!best || event.atMs < best.atMs || (event.atMs === best.atMs && event.order < best.order)) index = i;
      }
      let timer: { everyMs: number; nextMs: number; callback: () => void } | null = null;
      for (const interval of this.intervals.values()) {
        if (interval.nextMs <= until && (!timer || interval.nextMs < timer.nextMs)) timer = interval;
      }
      const event = index >= 0 ? this.events[index] : undefined;
      if (event && (!timer || event.atMs <= timer.nextMs)) {
        this.events.splice(index, 1);
        next = event;
      } else if (timer) {
        const due = timer;
        next = { atMs: due.nextMs, run: due.callback };
        due.nextMs += due.everyMs;
      }
      if (!next) break;
      this.nowMs = Math.max(this.nowMs, next.atMs);
      next.run();
    }
    this.nowMs = until;
  }

  /**
   * Transport factory that connects to `server` through this link.
   * @param openDelayMs time until the connection opens; null means it never opens and closes instead
   * @param account     who the connection belongs to (the session cookie); a fresh account per connection when absent
   */
  transportTo(server: FakeServer, openDelayMs: number | null = 0, account?: FakeAccount): TransportFactory {
    return (handlers: TransportHandlers) => {
      let live = true;
      let connection: FakeConnection | null = null;
      const toClient = (run: () => void) => {
        if (this.dropDownlink) return;
        const at = Math.max(this.lastDownlinkAt, this.nowMs + this.downlinkDelayMs());
        this.lastDownlinkAt = at;
        this.schedule(at, () => {
          if (live) run();
        });
      };
      if (openDelayMs === null) {
        this.schedule(this.nowMs + 1, () => {
          if (live) handlers.close();
        });
      } else {
        this.schedule(this.nowMs + openDelayMs, () => {
          if (!live) return;
          connection = server.accept(
            (frame) => toClient(() => handlers.message(frame.buffer.slice(frame.byteOffset, frame.byteOffset + frame.byteLength))),
            (code) => toClient(() => handlers.close(code)),
            account,
          );
          handlers.open();
        });
      }
      return {
        send: (frame) => {
          if (!live || !connection || this.dropUplink) return;
          this.sentByClient.push(frame);
          const target = connection;
          const at = Math.max(this.lastUplinkAt, this.nowMs + this.uplinkDelayMs());
          this.lastUplinkAt = at;
          this.schedule(at, () => target.receive(frame));
        },
        close: () => {
          if (!live) return;
          live = false;
          const target = connection;
          if (target) this.schedule(this.nowMs + this.uplinkDelayMs(), () => target.close());
        },
      };
    };
  }

  private schedule(atMs: number, run: () => void): void {
    this.events.push({ atMs, order: this.order++, run });
  }
}

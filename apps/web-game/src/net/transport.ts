/** What a GameClient needs from a connection. One implementation wraps WebSocket; tests use an in-process one. */
export interface Transport {
  /** Sends one binary frame. Calls before `open` or after `close` are dropped. */
  send(frame: Uint8Array<ArrayBuffer>): void;
  /** Closes the connection. The `close` handler is not called for a close requested here. */
  close(): void;
}

export interface TransportHandlers {
  open(): void;
  /** One received frame, as delivered: an ArrayBuffer for binary frames, a string for text frames. */
  message(data: unknown): void;
  /**
   * The connection ended or could not be established. Called at most once.
   * @param code WebSocket close code when the peer sent one (1006 means it did not)
   */
  close(code?: number): void;
}

export type TransportFactory = (handlers: TransportHandlers) => Transport;

/** WebSocket URL of the game endpoint on the page's own origin. */
export function gameSocketUrl(location: { protocol: string; host: string }, path: string): string {
  return `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}${path}`;
}

/** Transport over a browser WebSocket with binary frames. */
export function webSocketTransport(url: string): TransportFactory {
  return (handlers) => {
    const socket = new WebSocket(url);
    socket.binaryType = 'arraybuffer';
    let done = false;
    const finish = (notify: boolean, code?: number) => {
      if (done) return;
      done = true;
      socket.onopen = socket.onmessage = socket.onclose = socket.onerror = null;
      if (notify) handlers.close(code);
    };
    socket.onopen = () => handlers.open();
    socket.onmessage = (event) => handlers.message(event.data);
    // An error is always followed by close; reporting it once there is enough.
    socket.onclose = (event) => finish(true, event.code);
    return {
      send(frame) {
        if (!done && socket.readyState === WebSocket.OPEN) socket.send(frame);
      },
      close() {
        finish(false);
        socket.close();
      },
    };
  };
}

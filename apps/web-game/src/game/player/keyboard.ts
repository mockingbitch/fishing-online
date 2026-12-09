import { noKeys, type MoveKeys } from './inputMapping';

const BINDINGS: Record<string, keyof MoveKeys> = {
  KeyW: 'forward',
  ArrowUp: 'forward',
  KeyS: 'back',
  ArrowDown: 'back',
  KeyA: 'left',
  ArrowLeft: 'left',
  KeyD: 'right',
  ArrowRight: 'right',
  ShiftLeft: 'run',
  ShiftRight: 'run',
};

/** The part of `window` the keyboard needs; lets tests drive it without a DOM. */
export interface KeyEventSource {
  addEventListener(type: string, listener: (event: Event) => void): void;
  removeEventListener(type: string, listener: (event: Event) => void): void;
}

/** True for a field the player types into: keys there are text, not game controls. */
export function isTextEntry(target: unknown): boolean {
  if (typeof target !== 'object' || target === null) return false;
  const element = target as { tagName?: unknown; isContentEditable?: unknown };
  if (element.isContentEditable === true) return true;
  return typeof element.tagName === 'string' && /^(INPUT|TEXTAREA|SELECT)$/.test(element.tagName);
}

/**
 * Tracks the movement keys. Two physical keys may drive one action (W and ArrowUp),
 * so held keys are counted by code. Losing focus releases everything: the keyup of a
 * key held while the window loses focus never arrives.
 */
export class Keyboard {
  readonly keys: MoveKeys = noKeys();
  private readonly held = new Set<string>();

  constructor(private readonly source: KeyEventSource) {
    source.addEventListener('keydown', this.onKeyDown);
    source.addEventListener('keyup', this.onKeyUp);
    source.addEventListener('blur', this.releaseAll);
  }

  dispose(): void {
    this.source.removeEventListener('keydown', this.onKeyDown);
    this.source.removeEventListener('keyup', this.onKeyUp);
    this.source.removeEventListener('blur', this.releaseAll);
    this.releaseAll();
  }

  private readonly onKeyDown = (event: Event): void => {
    const { code } = event as KeyboardEvent;
    if (!(code in BINDINGS) || isTextEntry(event.target)) return;
    // Arrow keys would otherwise scroll the page.
    if (code.startsWith('Arrow')) event.preventDefault();
    this.held.add(code);
    this.refresh();
  };

  private readonly onKeyUp = (event: Event): void => {
    if (!this.held.delete((event as KeyboardEvent).code)) return;
    this.refresh();
  };

  private readonly releaseAll = (): void => {
    this.held.clear();
    this.refresh();
  };

  private refresh(): void {
    const keys = this.keys;
    keys.forward = keys.back = keys.left = keys.right = keys.run = false;
    for (const code of this.held) {
      const action = BINDINGS[code];
      if (action) keys[action] = true;
    }
  }
}

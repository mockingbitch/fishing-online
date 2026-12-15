import type { GameSystem } from '../engine/GameLoop';
import type { FishingFrame } from './frame';
import type { FishingGear } from './gear';
import { createHudModel, fillHudModel, HINT_TEXT } from './hudModel';

/** A DOM element as far as the HUD writer needs it. */
export interface HudElement {
  textContent: string | null;
  hidden: boolean;
  style: { width: string; left: string; top: string; height: string; opacity: string };
  dataset: Record<string, string | undefined>;
}

/** The nodes of the fishing HUD, rendered once by React (ui/FishingHud.tsx). Any may be missing. */
export interface FishingHudTargets {
  root?: HudElement | null;
  prompt?: HudElement | null;
  hint?: HudElement | null;
  notice?: HudElement | null;
  gauge?: HudElement | null;
  fill?: HudElement | null;
  slack?: HudElement | null;
  dragMarker?: HudElement | null;
  breakZone?: HudElement | null;
  dragText?: HudElement | null;
  lineText?: HudElement | null;
  power?: HudElement | null;
  powerFill?: HudElement | null;
  result?: HudElement | null;
  retrieve?: HudElement | null;
  zoomFrame?: HudElement | null;
  zoomLabel?: HudElement | null;
  /** The method selector button (B). */
  method?: HudElement | null;
}

export interface ZoomRectSource {
  readonly zoomRect: { x: number; y: number; w: number; h: number };
}

/**
 * Writes the fishing HUD straight into the DOM every frame, and only what changed.
 * React rendered the structure once and is not involved again (CLAUDE.md, invariant 9).
 */
export function createFishingHud(targets: FishingHudTargets, frame: FishingFrame, gear: FishingGear, zoom: ZoomRectSource): GameSystem & { clear(): void } {
  const model = createHudModel();
  // Last value written per element and property, so an unchanged frame touches nothing.
  const written = new Map<string, string>();
  // Keys of `written` are built once per element and property, not once per frame.
  const keys = new Map<string, Map<string, string>>();
  const keyOf = (name: string, property: string): string => {
    let byProperty = keys.get(name);
    if (!byProperty) keys.set(name, (byProperty = new Map()));
    let key = byProperty.get(property);
    if (key === undefined) byProperty.set(property, (key = `${name}.${property}`));
    return key;
  };
  /** @returns whether the value differs from what was last written */
  const changed = (name: string, property: string, value: string): boolean => {
    const key = keyOf(name, property);
    if (written.get(key) === value) return false;
    written.set(key, value);
    return true;
  };
  const text = (name: keyof FishingHudTargets, value: string) => {
    const el = targets[name];
    if (el && changed(name, 'text', value)) el.textContent = value;
  };
  const hidden = (name: keyof FishingHudTargets, value: boolean) => {
    const el = targets[name];
    if (el && changed(name, 'hidden', value ? '1' : '0')) el.hidden = value;
  };
  const style = (name: keyof FishingHudTargets, property: keyof HudElement['style'], value: string) => {
    const el = targets[name];
    if (el && changed(name, property, value)) el.style[property] = value;
  };
  const data = (name: keyof FishingHudTargets, key: string, value: string) => {
    const el = targets[name];
    if (el && changed(name, key, value)) el.dataset[key] = value;
  };
  const pct = (value: number) => `${value.toFixed(1)}%`;

  const write = () => {
    const m = fillHudModel(model, frame, gear);
    hidden('root', !m.visible);
    if (!m.visible) {
      // The zoom frame and the result live outside the root's flow; hide them too.
      hidden('zoomFrame', true);
      hidden('result', true);
      hidden('method', true);
      return;
    }
    // A cast is out (waiting, biting, fighting): the new player's controls panel steps aside (app.css),
    // the HUD's own line carries the keys that matter now.
    data('root', 'cast', frame.status === 'fishing' ? 'out' : 'in');
    text('prompt', m.prompt);
    text('hint', m.hint ? HINT_TEXT[m.hint] : '');
    data('hint', 'hint', m.hint ?? '');
    text('notice', m.noticeText);
    hidden('notice', m.noticeText === '');

    data('gauge', 'active', m.gaugeActive ? 'true' : 'false');
    style('fill', 'width', pct(m.fillPercent));
    data('fill', 'level', m.level);
    style('slack', 'width', pct(m.slackPercent));
    style('dragMarker', 'left', pct(m.dragPercent));
    style('breakZone', 'left', pct(m.breakPercent));
    text('dragText', m.dragText);
    text('lineText', m.lineText);

    hidden('power', !m.powerVisible);
    style('powerFill', 'width', pct(m.powerPercent));
    hidden('retrieve', !m.retrieveVisible);
    // Written only when the selection or its availability changes (a key press, a phase change).
    hidden('method', !m.methodVisible);
    text('method', m.methodText);
    data('method', 'enabled', m.methodEnabled ? 'true' : 'false');
    data('method', 'method', frame.selectedMethod);

    hidden('result', m.resultKey === '');
    text('result', m.resultText);
    data('result', 'tone', m.resultTone);
    data('result', 'highlight', m.resultHighlight ? 'true' : 'false');

    hidden('zoomFrame', !m.zoomVisible);
    text('zoomLabel', m.zoomLabel);
    if (m.zoomVisible) {
      const rect = zoom.zoomRect;
      style('zoomFrame', 'left', pct(rect.x * 100));
      style('zoomFrame', 'top', pct((1 - rect.y - rect.h) * 100));
      style('zoomFrame', 'width', pct(rect.w * 100));
      style('zoomFrame', 'height', pct(rect.h * 100));
    }
  };

  return {
    frameUpdate: write,
    /** The game stopped: nothing fishing-related may stay on screen. */
    clear() {
      for (const name of ['root', 'zoomFrame', 'result', 'power', 'retrieve', 'notice', 'method'] as const) {
        const el = targets[name];
        if (el) el.hidden = true;
      }
      written.clear();
    },
  };
}

import type { GameSystem } from './engine/GameLoop';
import type { TextTarget } from './engine/fpsReadout';
import type { PlayerSimulation } from './player/playerSimulation';

/** DOM nodes of the debug readout. Any of them may be missing. */
export interface DebugTargets {
  position?: TextTarget | null;
  pending?: TextTarget | null;
  correction?: TextTarget | null;
  /** Which view the main camera shows. */
  camera?: TextTarget | null;
}

/**
 * Writes the movement debug values straight into the DOM a few times per second.
 * No React state is involved (CLAUDE.md invariant 9).
 */
export function createDebugReadout(targets: DebugTargets, sim: PlayerSimulation, refreshSeconds: number, cameraMode: () => string = () => ''): GameSystem {
  let elapsed = refreshSeconds;
  const shown = { position: '', pending: '', correction: '', camera: '' };
  const write = (key: keyof typeof shown, text: string) => {
    const target = targets[key];
    if (!target || shown[key] === text) return;
    shown[key] = text;
    target.textContent = text;
  };
  return {
    frameUpdate(frameSeconds) {
      elapsed += frameSeconds;
      if (elapsed < refreshSeconds) return;
      elapsed = 0;
      const rendered = sim.rendered;
      write('position', rendered.hasPosition ? `${rendered.x.toFixed(2)}, ${rendered.z.toFixed(2)}` : '–');
      write('pending', sim.stalledTicks > 0 ? `${sim.pendingInputs} (stalled ${sim.stalledTicks} ticks)` : String(sim.pendingInputs));
      write('correction', `${(sim.lastCorrectionM * 100).toFixed(1)} cm (${sim.correctionCount} total)`);
      write('camera', cameraMode() === 'first' ? 'first person' : 'third person');
    },
  };
}

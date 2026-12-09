import { describe, expect, it } from 'vitest';
import { cameraConfig } from './cameraConfig';
import { applyLookDrag, bearingTo, createFirstPerson, easeYaw, firstPersonEye, lookTarget, toggleView, wheelStep } from './firstPerson';
import { applyZoom, createOrbit } from './orbit';
import { listenViewToggle } from './viewToggle';

const fp = cameraConfig.firstPerson;
const flat = () => 0;

describe('first-person eye and look', () => {
  it('puts the eye at head height, ahead of the face along the facing', () => {
    const eye = firstPersonEye({ x: 0, y: 0, z: 0 }, 3, 1, -2, Math.PI / 2, flat);
    expect(eye.y).toBeCloseTo(1 + fp.eyeHeightM);
    expect(eye.x).toBeCloseTo(3 + fp.eyeForwardM);
    expect(eye.z).toBeCloseTo(-2);
  });

  it('keeps the eye above the surface by the clearance', () => {
    const eye = firstPersonEye({ x: 0, y: 0, z: 0 }, 0, 0, 0, 0, () => 5);
    expect(eye.y).toBeCloseTo(5 + cameraConfig.clearanceM);
  });

  it('does not move the eye forward along a facing that is not a number', () => {
    const eye = firstPersonEye({ x: 0, y: 0, z: 0 }, 1, 0, 1, Number.NaN, flat);
    expect(eye.x).toBe(1);
    expect(eye.z).toBe(1);
  });

  it('looks along yaw (0 is +z), down for a positive pitch, up for a negative one', () => {
    const eye = { x: 0, y: 2, z: 0 };
    const ahead = lookTarget({ x: 0, y: 0, z: 0 }, eye, 0, 0, 10);
    expect(ahead).toEqual({ x: 0, y: 2, z: 10 });
    const right = lookTarget({ x: 0, y: 0, z: 0 }, eye, Math.PI / 2, 0, 10);
    expect(right.x).toBeCloseTo(10);
    expect(right.z).toBeCloseTo(0);
    expect(lookTarget({ x: 0, y: 0, z: 0 }, eye, 0, 0.5, 10).y).toBeLessThan(2);
    expect(lookTarget({ x: 0, y: 0, z: 0 }, eye, 0, -0.5, 10).y).toBeGreaterThan(2);
  });
});

describe('first-person drag', () => {
  it('turns the shared yaw and its own pitch, within the first-person limits', () => {
    const view = createFirstPerson();
    const orbit = createOrbit(0);
    const orbitPitch = orbit.pitch;
    applyLookDrag(view, orbit, 100, 0);
    expect(orbit.yaw).toBeCloseTo(100 * cameraConfig.dragSensitivity);
    expect(orbit.pitch).toBe(orbitPitch);
    applyLookDrag(view, orbit, 0, 1e5);
    expect(view.pitch).toBe(fp.maxPitch);
    applyLookDrag(view, orbit, 0, -1e5);
    expect(view.pitch).toBe(fp.minPitch);
    // Up to the sky and down to the rod, which third person never allows.
    expect(fp.minPitch).toBeLessThan(0);
    expect(fp.maxPitch).toBeGreaterThan(cameraConfig.maxPitch - 0.2);
  });

  it('keeps the yaw within (-π, π]', () => {
    const view = createFirstPerson();
    const orbit = createOrbit(3);
    applyLookDrag(view, orbit, 200, 0);
    expect(orbit.yaw).toBeLessThanOrEqual(Math.PI);
    expect(orbit.yaw).toBeGreaterThan(-Math.PI);
  });
});

describe('view toggle', () => {
  it('V switches both ways and enters looking ahead', () => {
    const view = createFirstPerson();
    expect(view.mode).toBe('third');
    view.pitch = 1;
    expect(toggleView(view)).toBe('first');
    expect(view.pitch).toBe(fp.initialPitch);
    expect(toggleView(view)).toBe('third');
  });

  it('wheel in at the closest zoom enters first person only after enough scroll', () => {
    const view = createFirstPerson();
    const orbit = createOrbit(0);
    // Far out the wheel zooms.
    expect(wheelStep(view, orbit, -100)).toBe('zoom');
    for (let i = 0; i < 50; i++) applyZoom(orbit, -100);
    expect(orbit.distance).toBe(cameraConfig.minDistanceM);
    const small = fp.enterWheelDelta / 3;
    expect(wheelStep(view, orbit, -small)).toBe('none');
    expect(view.mode).toBe('third');
    // Scrolling out in between starts the count again.
    expect(wheelStep(view, orbit, 10)).toBe('zoom');
    expect(wheelStep(view, orbit, -small)).toBe('none');
    expect(wheelStep(view, orbit, -small)).toBe('none');
    expect(wheelStep(view, orbit, -small)).toBe('enter-first');
    expect(view.mode).toBe('first');
  });

  it('wheel in first person: in does nothing, out returns to third person at the closest zoom', () => {
    const view = createFirstPerson();
    const orbit = createOrbit(0);
    toggleView(view);
    expect(wheelStep(view, orbit, -100)).toBe('none');
    expect(view.mode).toBe('first');
    expect(wheelStep(view, orbit, 1)).toBe('leave-first');
    expect(view.mode).toBe('third');
    expect(orbit.distance).toBe(cameraConfig.minDistanceM);
  });

  it('ignores a wheel step that is zero or not a number', () => {
    const view = createFirstPerson();
    const orbit = createOrbit(0);
    expect(wheelStep(view, orbit, 0)).toBe('none');
    expect(wheelStep(view, orbit, Number.NaN)).toBe('none');
  });
});

describe('fight yaw in first person', () => {
  it('bears straight at the fish, NaN when on top of it', () => {
    expect(bearingTo(0, 0, 0, 10)).toBeCloseTo(0);
    expect(bearingTo(0, 0, 10, 0)).toBeCloseTo(Math.PI / 2);
    expect(bearingTo(1, 1, 1, 1)).toBeNaN();
  });

  it('eases part of the way, the shorter way round, and holds on NaN', () => {
    const rate = 2.5;
    const once = easeYaw(0, 1, rate, 0.1);
    expect(once).toBeCloseTo(1 - Math.exp(-rate * 0.1));
    let yaw = 3;
    // From +3 to -3 is 0.28 rad the short way, across ±π.
    for (let i = 0; i < 200; i++) yaw = easeYaw(yaw, -3, rate, 0.05);
    expect(yaw).toBeCloseTo(-3, 3);
    expect(easeYaw(0.5, Number.NaN, rate, 0.1)).toBe(0.5);
    const across = easeYaw(3, -3, rate, 0.1);
    expect(Math.abs(across)).toBeGreaterThan(3);
  });
});

describe('V key', () => {
  const source = () => {
    const listeners: ((event: Event) => void)[] = [];
    return {
      listeners,
      addEventListener: (_type: string, listener: (event: Event) => void) => listeners.push(listener),
      removeEventListener: (_type: string, listener: (event: Event) => void) => listeners.splice(listeners.indexOf(listener), 1),
      press: (init: Record<string, unknown>) => {
        for (const listener of [...listeners]) listener({ code: 'KeyV', repeat: false, ctrlKey: false, altKey: false, metaKey: false, target: null, ...init } as unknown as Event);
      },
    };
  };

  it('toggles on V, not while typing, not on repeat, not with Ctrl (paste)', () => {
    const keys = source();
    let toggles = 0;
    const stop = listenViewToggle(keys, () => toggles++);
    keys.press({});
    expect(toggles).toBe(1);
    keys.press({ target: { tagName: 'INPUT' } });
    keys.press({ target: { tagName: 'TEXTAREA' } });
    keys.press({ target: { isContentEditable: true } });
    keys.press({ repeat: true });
    keys.press({ ctrlKey: true });
    keys.press({ metaKey: true });
    keys.press({ code: 'KeyB' });
    expect(toggles).toBe(1);
    stop();
    expect(keys.listeners).toHaveLength(0);
    keys.press({});
    expect(toggles).toBe(1);
  });
});

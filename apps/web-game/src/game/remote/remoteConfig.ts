/**
 * How other players are drawn. Presentation only: nothing here changes what the server
 * decides. Status of every number: assumed (design docs/design/phase-4-multiplayer.md,
 * sections 5 and 6, or chosen for looks), not playtested.
 */
/** Opacity of another player's name: faded while they are away (tab hidden or connection lost, PlayerState.away). */
export function nameplateAlpha(away: boolean): number {
  return away ? remoteConfig.nameplate.awayAlpha : 1;
}

export const remoteConfig = {
  /** Other players are drawn this many server ticks behind the newest one, so there are two states to interpolate between. Design: 3. */
  interpDelayTicks: 3,
  /** History kept per player. Design: about 1 s. */
  bufferSeconds: 1,
  /** Past the newest state, motion is carried on for at most this many ticks, then held. Design: 1. */
  maxExtrapolateTicks: 1,
  /** Two consecutive states further apart than this are a teleport (respawn, correction): no sliding between them. Design: 2 m. */
  teleportM: 2,
  /** A fish someone landed stays in their hand this long, with the catch line over their head. Design: about 3 s. */
  landedShowSeconds: 3,
  /** The lake-wide line about a landed fish stays this long. Design: 5 s. */
  lakeNoticeSeconds: 5,
  /** Lake-wide lines shown at once; older ones go first. */
  lakeNoticeMax: 3,
  /** Segments of another player's fishing line. Design: about 8. */
  lineSegments: 8,
  /** Ripple rings each other player's float and fish may show at once. */
  ripples: 5,
  /** Fish drawn in the hand: length in metres = this times the cube root of the weight in grams (2.35 kg: about 0.5 m). */
  fishLengthPerCbrtGram: 0.038,
  nameplate: {
    /** Height of the name above the feet. */
    heightM: 2.15,
    /** Height of the catch line above the feet. */
    catchHeightM: 2.5,
    /** World height of the name's plane; its width follows the text. */
    planeHeightM: 0.28,
    catchPlaneHeightM: 0.3,
    /** Opacity of the name while the player is away (tab hidden or connection lost). */
    awayAlpha: 0.35,
    /** Texture height in pixels; the width follows the text. */
    textureHeightPx: 64,
  },
  /** Ground speed below which another player is drawn standing. */
  walkFromMs: 0.15,
  /** How fast the drawn walking speed follows the measured one, 1/seconds. */
  speedSmoothing: 10,
} as const;

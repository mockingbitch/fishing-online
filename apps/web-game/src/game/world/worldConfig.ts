/**
 * Presentation settings of the lake scene. Where things that matter to play are comes
 * from game-data, not from here: the walkable band from the zone's `world`, and the
 * reed beds (a habitat: grass carp live in front of them) from the zone's
 * `features.reedArcs`. This file only says how they look.
 * Heights are metres; the water surface is y = 0.
 */
export const worldConfig = {
  seed: 20261202,
  terrain: {
    /** Height of the ground at the shoreline, so the walkable band never touches the water. */
    shoreLipM: 0.12,
    /** Rise of the beach above the lip, reached `beachLengthM` from the shoreline. */
    beachRiseM: 0.9,
    beachLengthM: 6,
    /** Extra rise between the end of the beach and the outer edge of the band. */
    plateauRiseM: 0.3,
    lakeDepthM: 2.5,
    /** Horizontal distance over which the bed drops to full depth. */
    lakeSlopeLengthM: 10,
    /** Hills beyond the walkable band hide the edge of the world. */
    hillHeightM: 10,
    hillLengthM: 48,
    hillNoiseCellM: 34,
    bumpAmplitudeM: 0.1,
    bumpCellM: 9,
    /** How far the terrain mesh continues beyond the outer edge of the band. */
    skirtM: 110,
    /** Side length of one repeat of the ground texture. */
    textureTileM: 5,
  },
  /**
   * Radial positions of the terrain rings, metres from the shoreline along a ray from
   * the lake centre (negative = towards the centre). Dense where the slope changes and
   * where the player walks, so the mesh matches groundHeight() to within about a centimetre.
   */
  terrainRingsBeforeBandM: [-30, -16, -10, -7, -5, -3.5, -2.5, -1.75, -1.2, -0.8, -0.5, -0.25],
  /** Spacing of rings inside the band, and offsets of the rings beyond it. */
  terrainBandRingStepM: 0.5,
  terrainRingsBeyondBandM: [0.75, 1.5, 2.5, 4, 6, 8, 11, 14, 18, 23, 29, 36, 44, 53, 64, 76, 92, 110],
  /**
   * Graybox terrain of a channel zone (docs/design/phase-6-river-step0.md section 5): where the
   * water and the walkable bank are comes from the zone's `world` in game-data; these numbers only
   * shape what is drawn around them. All `assumed`, none playtested; the river gets its own look later.
   */
  channel: {
    /** Depth of the channel bed below the water surface. */
    depthM: 2.2,
    /** Horizontal distance from the water's edge over which the bed drops to full depth. */
    bedSlopeM: 4,
    /** Rise of the bank above the shore lip (terrain.shoreLipM), reached over `bankEdgeM` (smoothstep). */
    bankRiseM: 0.45,
    bankEdgeM: 1.2,
    /** Flat far bank beyond the water before the hills start. */
    farBankFlatM: 6,
    /** Hills beyond the walkable band, the far bank and the two ends of the reach. */
    hillHeightM: 9,
    hillLengthM: 36,
    /** How far the terrain mesh continues beyond all that. */
    skirtM: 90,
    mesh: {
      /** Grid spacing over the bank and the water, outside it, and near the water's edges and ends. */
      stepM: 1,
      outerStepM: 4,
      edgeStepM: 0.25,
      edgeHalfM: 2.5,
    },
    /** Graybox solids (a groyne): how far they stand above the water. */
    solidTopM: 0.5,
  },
  water: {
    /** Side length of one repeat of the ripple normal map. */
    rippleTileM: 7,
    rippleStrength: 0.22,
    /** Scroll speed of the ripples, tiles per second. */
    scrollU: 0.012,
    scrollV: 0.02,
  },
  trees: {
    count: 560,
    /** Trunks stand at least this far beyond the outer edge of the band. */
    minBeyondBandM: 2.5,
    maxBeyondBandM: 70,
    minSpacingM: 3.2,
  },
  reeds: {
    /** Reed clumps per metre of shoreline inside a reed arc of the zone (game-data). */
    clumpsPerMetre: 0.9,
    /** Clumps stand in the shallows, this far inside the shoreline. */
    minInsideShoreM: 0.7,
    maxInsideShoreM: 3.2,
    /** No reeds this close to a spawn point: the water in front of it stays open. */
    spawnClearanceM: 11,
    maxRootDepthM: 0.5,
  },
  props: {
    /** Gap between a prop's footprint and the walkable band. */
    bandMarginM: 0.3,
    spawnClearanceM: 3,
    /** Props in the water keep this far from spawn points, so the water in front of them stays open. */
    waterSpawnClearanceM: 11,
    /** Copies per asset id; ids not listed get `defaultCopies`. */
    copies: { 'boulder-01': 9, 'boulder-02': 9, 'tree-stump-01': 5, 'fallen-log-01': 5, 'wooden-bucket-01': 1 } as Record<string, number>,
    defaultCopies: 2,
  },
  shadows: {
    /** Side of the square area around the player that receives shadows. */
    frustumSizeM: 64,
    lightDistanceM: 90,
  },
  /**
   * Sun shadows and the post-processing pipeline (bloom, FXAA) are made only once the first sky
   * probe is the environment, or after this many seconds of frames at most, so the probe is not
   * slowed by them at start-up (design phase-6-readability.md section 2.9). Tone mapping is in the
   * materials until then. `assumed`.
   */
  heavyEffectsAfterS: 2.5,
  /**
   * The post-processing pipeline is attached once its shaders have compiled (lakeScene
   * applyPostProcessing), or after this many seconds of frames at most. `assumed`.
   */
  pipelineWarmupMaxS: 20,
} as const;

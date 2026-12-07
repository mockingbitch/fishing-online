/**
 * Client-side settings for fishing: input handling and presentation only. Nothing in
 * here decides an outcome; forces, timings of the fish and distances are the server's
 * and come from game-data.
 *
 * Status of every number in this file: assumed, taken from the Phase -1 prototype's
 * presenter where one existed, not playtested.
 */
export const fishingConfig = {
  input: {
    /**
     * A left-button press whose pointer moves further than this from where it went
     * down is a camera drag, not a press: it does not cast and does not strike. CSS pixels.
     */
    dragThresholdPx: 8,
    /** Time to wind a cast up from power 0 to 1 while the button is held. */
    castChargeSeconds: 1.1,
    /**
     * A press shows as a wind-up (power bar, character turning) only after this long.
     * A camera drag starts with the same button; it should not flash the bar or turn the character.
     */
    chargeShowAfterSeconds: 0.12,
    /**
     * Added to the server's cast cooldown (game-data fishing.json, cast.cooldownS). For that
     * long after a cast ended, or was refused, the primary button does nothing: the server
     * would refuse the cast as too soon, and the last press of a strike or of reeling must
     * not throw the next cast by accident.
     */
    castCooldownMarginSeconds: 0.15,
    /** Wheel travel (pixels of deltaY) for one click of the drag knob, so a trackpad swipe is a few clicks. */
    wheelPixelsPerDragStep: 80,
    /** Pixels one wheel "line" counts for when the browser reports lines instead of pixels. */
    wheelPixelsPerLine: 40,
    /** Clicks of the drag knob that may wait to be sent; more than this is thrown away. */
    maxPendingDragSteps: 12,
    /** Clicks sent in one ReelInput; the server clamps each message to a small number. */
    maxDragStepsPerMessage: 4,
    /** Shortest time between two ReelInput messages: at most 10 per second. */
    reelMinIntervalSeconds: 0.1,
    /**
     * If FishingState.reeling disagrees with the flag last sent for this long (12 ticks: well over
     * a normal round trip, so latency alone does not trigger it), the flag is sent again.
     */
    reelResyncSeconds: 0.4,
    /** Shortest time between two StrikeRequests, and between two RetrieveRequests. */
    requestRepeatSeconds: 0.4,
    /**
     * Inputs without a direction that the server must have acknowledged, after the last
     * directional one, before a CastRequest goes out. The server refuses a cast
     * (REASON_MOVING) from a player who moved on the previous tick or still has a
     * directional input queued. One acknowledged still input means the queue holds no
     * directional input any more and the newest tick was spent standing; the second is margin.
     */
    castStillInputs: 2,
    /** A cast the server neither accepts nor rejects in this time is given up, so the player is never stuck. */
    castAckTimeoutSeconds: 3,
  },
  clock: {
    /** Share of the difference to a new snapshot's timing that the tick clock takes on. */
    smoothing: 0.1,
    /** A snapshot this far off the clock replaces it at once (join, a stalled tab). */
    snapMs: 250,
  },
  hud: {
    /** How long a result stays on screen if the player does nothing. */
    resultSeconds: 10,
    /** How long cast feedback (rejected, no answer) stays on screen. */
    noticeSeconds: 3.5,
    /** Coaching thresholds: share of the spool that is out, and tension over breaking strength. */
    spoolWarnShare: 0.85,
    strainWarn: 0.85,
    strainCaution: 0.6,
    /** Right end of the tension gauge, as a multiple of the larger of breaking strength and maximum drag. */
    gaugeHeadroom: 1.08,
  },
  rod: {
    lengthM: 3.2,
    /** Part of the rod behind the hand. */
    buttM: 0.3,
    points: 12,
    radiusButtM: 0.016,
    radiusTipM: 0.004,
    /** How far the tip is pulled towards the line at full bend (tension >= rod power). */
    maxTipPullM: 1.5,
    /** Elevation above the horizon, radians, per situation. */
    carryElevation: 1.1,
    waitElevation: 0.8,
    chargeElevation: 1.75,
    castElevation: 0.35,
    fightElevation: 0.95,
    fightElevationDrop: 0.15,
    /** How much of the fish's bearing (relative to the character's facing) the rod follows in a fight. */
    fightYawFollow: 0.8,
    maxFightYaw: 1.2,
    /** Extra elevation at the start of a strike, and how long the flick lasts. */
    strikeFlick: 0.45,
    strikeSeconds: 0.3,
    castSwingSeconds: 0.35,
    /** How fast the rod eases to its target direction, 1/seconds. */
    easeRate: 8,
    /** Pose of the arm that holds the rod, radians (walkCycle conventions). */
    armShoulder: 0.75,
    armElbow: 1.0,
  },
  line: {
    segments: 24,
    /** Fixed step of the rope solver and the most steps run for one frame. */
    stepSeconds: 1 / 60,
    maxStepsPerFrame: 8,
    iterations: 12,
    gravity: 9.8,
    /** Velocity kept per step, in air and in water. */
    airDamping: 0.985,
    waterDamping: 0.82,
    /**
     * A slack line lies this far above the water surface and this far above the ground. Not under
     * the water: it is opaque, and on the real server's long waits the line simply vanished.
     */
    waterClearanceM: 0.01,
    groundClearanceM: 0.02,
    /** An endpoint that moves further than this in one frame re-lays the rope instead of whipping it. */
    resetJumpM: 4,
    /** Rope length over the straight distance between its ends, minus one. */
    slackIdle: 0.02,
    slackCasting: 0.03,
    slackWaiting: 0.015,
    slackFightLoose: 0.07,
    slackFightTaut: 0.002,
    /** Share of gravity acting on the line at full tautness (1 when slack): tension holds a tight line up. */
    weightTaut: 0.15,
    /** Share of its distance to the straight line that a point of a fully taut line covers per step. */
    straightenPerStep: 0.08,
    /** Tension at which the line is drawn fully straight. Display only. */
    tautTensionN: 10,
    /** Length of line hanging from the tip when not fishing. */
    idleDropM: 1.6,
    /** Extra height of the float's arc in mid-cast. */
    castArcM: 3,
  },
  float: {
    /** A dip deeper than this makes a ripple and a sound. */
    plipDepthM: 0.015,
    /** Lean at tilt 1, radians. */
    maxTiltRad: 1.4,
  },
  zoom: {
    /** Inset rectangle as shares of the canvas: x from the left, y from the bottom (Babylon's viewport convention). */
    high: { x: 0.68, y: 0.6, w: 0.3, h: 0.34 },
    /** Fewer pixels to draw twice on the low preset; the float stays the same size inside it. */
    low: { x: 0.74, y: 0.66, w: 0.24, h: 0.27 },
    /** Least width of water the inset shows at the float. */
    widthM: 2.4,
    /** Water shown beyond the furthest sideways travel of a float (game-data), on each side. */
    driftMarginM: 0.5,
    /** Camera position relative to the character: above the head and a step towards the float. */
    heightM: 3.2,
    forwardM: 0.8,
  },
  fightCamera: {
    /** The camera looks at a point this share of the way from the character to the fish, at most `maxShiftM` away. */
    targetShare: 0.2,
    maxShiftM: 3.5,
    /** The camera stands this far to one side of the line to the fish, radians, so the character does not hide it. */
    sideAngle: 0.38,
    /** Boom length: `distanceBaseM` plus `distancePerM` for every metre to the fish, within the camera's limits. */
    distanceBaseM: 5,
    distancePerM: 0.3,
    minPitch: 0.3,
    /** How fast the camera turns towards the fight framing, 1/seconds. */
    turnRate: 2.5,
    blendRate: 3,
    /** Shake starts at this strain (tension over breaking strength) and grows by `shakeM` metres per unit above it. */
    shakeFromStrain: 0.8,
    shakeM: 0.25,
  },
  effects: {
    ripples: 14,
    /** The fish's shadow shows within this distance of the angler and is fully dark this much closer. */
    shadowFromM: 9,
    shadowFadeM: 6,
    shadowMaxAlpha: 0.5,
    wakeIntervalSeconds: 0.5,
  },
  /**
   * How the line, the float, the rings and the hooked fish take the light (design
   * phase-6-readability.md sections 2.2-2.4). Each is one value for every hour and weather,
   * `assumed`; none is fitted per time or weather to the contrast measurement.
   */
  look: {
    /**
     * The line's colour is the mean light around it (SkyLook.skyLight) times this one number, the same
     * at every hour and weather. Its value is NOT derived from physics: it was tuned once, at clear
     * midday only, to the design's floor for the bite there (phase-6-readability.md 2.2: mean |dL*| at
     * least 0.8 of its value before the change). Measured 2026-12-04: 0.6 left High at 2.84 against a
     * floor of 3.39; 2 gives Low 6.84 / High 4.28 against 6.60 / 3.39. A value at or below 1 (what a
     * white diffuse thread would be) does not reach the floor: between 0.6 and 2 only these two were
     * measured, and Low needs about 1.6 or more. `assumed`.
     */
    lineReflectance: 2,
    /** Tint of the line (clear mono, a little warm). */
    lineTint: [0.93, 0.94, 0.9] as const,
    /**
     * The float's paint is fluorescent: it glows in proportion to the daylight that excites it
     * (no glow under the moon). Full glow (the material's emissive) at this horizontal
     * illuminance (SkyLook.illuminance at clear midday).
     */
    fluorescenceFullAt: 3.75,
  },
  /** The float and the hooked fish at night (Phase 6). `assumed`, chosen once from real glow sticks and moonlit water. */
  night: {
    /** A glow stick on top of the float, switched on as night falls (SkyLook.night above this): the angler puts it on. */
    glowFrom: 0.05,
    stickHeightM: 0.1,
    stickDiameterM: 0.012,
    /** Emitted colour of the stick, linear: a real light source, the same all night. */
    stickColor: [0.35, 1, 0.3] as const,
    /** Additive halo around the stick, a camera-facing square of this side. */
    haloSizeM: 0.34,
    haloColor: [0.2, 0.75, 0.18] as const,
    haloAlpha: 0.85,
    /**
     * The hooked fish near the surface (design phase-6-readability 2.4): the broken water's facets
     * glint with the direct light, `glintShare` of it (a few % of facets face the source, Fresnel near
     * normal is 0.02: `assumed` 0.05), while calm water mirrors `waterReflectance` of the sky (Fresnel
     * of water at about 70 degrees from the normal, the view from the bank at a few metres: `assumed`
     * 0.1). The brighter one decides the layer: glints, additive with opacity streakMaxAlpha, or a dark
     * patch with opacity effects.shadowMaxAlpha. Glints do not yet depend on where the sun or moon is
     * relative to the camera (real glitter is only near the mirror path); not done, noted.
     */
    glintShare: 0.05,
    waterReflectance: 0.1,
    streakMaxAlpha: 0.45,
    /** Colour of the dark back. */
    shadowColor: [0.01, 0.025, 0.03] as const,
  },
} as const;

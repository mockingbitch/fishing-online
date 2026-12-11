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
    /**
     * Part of the rod, from the tip, that bends with the bottom rod tip deflection (tip_dy): 0.35 of
     * 3.2 m, about 1.1 m, so the painted tip and the bell dip while the dark blank stays still on its
     * rests. assumed, not playtested.
     */
    tipFlexFraction: 0.35,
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
    /**
     * A plip already sounding is cut when the plunge of the same dive comes within this long: the
     * plunge's "bloop" stands for it (docs/design/phase-6-snakehead.md section 5). No plip is held
     * back waiting for a plunge. `assumed`.
     */
    plipSuppressS: 0.1,
    /**
     * A float cue already this late when its frame comes is dropped (a hidden tab, a long frame),
     * like the bell's staleS. Never the surfacing: it is the cue to strike and its newest one always
     * sounds while the bite lasts; nor the newest plunge while the bite lasts. `assumed`.
     */
    cueStaleS: 0.25,
    /**
     * Rings on the water at the float for each float cue (ringsFor), [size m, life s]: the plip one
     * small ring; the plunge ("bụp") boils, a wide ring and two inside it; the surfacing ("lóc") one
     * ring a little wider than a plip's. Presentation, `assumed`.
     */
    rings: {
      plip: [[0.7, 0.8]],
      plunge: [
        [2.2, 1.3],
        [1.3, 1.0],
        [0.6, 0.7],
      ],
      surface: [[0.9, 0.9]],
    } as Record<'plip' | 'plunge' | 'surface', ReadonlyArray<readonly [number, number]>>,
    /** Lean at tilt 1, radians. */
    maxTiltRad: 1.4,
    /**
     * Shape of the drawn float above its rest point (the waterline): a stem this tall, a ball of
     * this diameter centred at `tipCentreM`; the night glow stick stands on the ball's top. The top of
     * the stick (floatTopM) must go under on a plunge: a floatPose test checks it against species.json.
     */
    stemHeightM: 0.26,
    tipDiameterM: 0.08,
    tipCentreM: 0.28,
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
  /**
   * Bottom fishing (Phase 6, docs/content/techniques/bottom-fishing.md 3.3, 3.4 and section 4;
   * docs/design/phase-6-bottom-fishing.md section 6). Presentation only: the server decides the
   * method, where the sinker lands, the bite and the tip deflection; these numbers only say how
   * the rod, the inset, the cameras and the bell show it. Every number `assumed`, not playtested.
   */
  bottom: {
    /** The rod on its rests: elevation above the horizon, radians (34 degrees). */
    restElevationRad: 0.6,
    /** Front and rear rests, metres ahead of the angler along the cast. */
    frontRestM: 0.7,
    rearRestM: 0.1,
    /** Height of the rear rest's fork above the ground; the front one follows from the elevation. */
    rearRestHeightM: 0.2,
    /**
     * The rests stand this far to the angler's right of the cast line, so the butt does not go
     * through the legs. Not in the proposal; chosen by eye. `assumed`.
     */
    restSideM: 0.35,
    restDiameterM: 0.02,
    /** Painted tip: this length of the rod's end in orange and white bands, as on real quiver tips. */
    paintedTipM: 0.3,
    paintedTipDiameterM: 0.009,
    paintedBands: 6,
    /** The sinker that replaces the float. */
    sinkerDiameterM: 0.03,
    /** Rope slack while the line runs from the tip down to the sinker (tightened to the bell). */
    lineSlack: 0.004,
    /** Splash of the sinker: a column of water this high and wide, for this long. */
    splashHeightM: 0.55,
    splashDiameterM: 0.16,
    splashSeconds: 0.45,
    /** The bell: clipped this far down the rod from the tip, hanging this far below its clip, about 13 px in the inset. */
    bellFromTipM: 0.22,
    bellDropM: 0.03,
    bellDiameterM: 0.022,
    /** How the bell swings: radians per m/s of tip speed, the most it swings, and its spring (1/s) and damping. */
    bellSwingPerMs: 6,
    bellMaxSwingRad: 0.9,
    bellSpringRate: 22,
    bellDamping: 5,
    /** Pose of the free right arm while the rod rests, radians (walkCycle conventions). */
    restArmShoulder: 0.05,
    restArmElbow: 0.2,
    /**
     * Rod tip inset: the camera stands to the right of the cast, `sideM` across from the tip, `backM`
     * back towards the angler, `heightM` above the ground, looking up (about 29 degrees) at the tip at
     * rest, so the rod is seen side-on against the sky. `widthM` of the world fits across the inset at the tip.
     * It aims `lookBelowM` under the tip at rest: the inset is about 0.38 m tall at the tip, so the tip at
     * rest sits in its upper part and a pull of up to maxTipDeflectM (0.3 m) stays in frame (aimed at the
     * tip itself, a 0.14 m dip already reached the bottom edge in contrast-shots). Assumed.
     */
    tipInset: { sideM: 1.6, backM: 0.3, heightM: 1.1, widthM: 0.6, lookBelowM: 0.1 },
    /** A glow stick on the tip at night, switched on with the float's (night.glowFrom). */
    tipGlowLengthM: 0.05,
    tipGlowDiameterM: 0.008,
    /**
     * "Waiting on the bottom" framing of the third-person camera while the rod rests (WAITING, BITING):
     * looking at a point between the rests and the tip at `targetHeightM`, from `distanceM`, turned
     * `yawOffsetRad` (70 degrees) from the cast towards its left so the camera stands on the right and
     * sees the rod side-on, at `pitch`. Rates in 1/s. Any drag or zoom hands the camera back to the player.
     * When the rod no longer rests, the camera turns back to the cast direction at `turnRate` (unless the
     * player took it), until within `returnDoneRad`. All assumed (not playtested).
     */
    waitView: { distanceM: 4.0, yawOffsetRad: 1.22, pitch: 0.04, targetHeightM: 1.8, blendRate: 2.5, turnRate: 2.5, returnDoneRad: 0.01 },
    /** First person while the rod rests: the look turns to the cast direction and its pitch eases to this (slightly up, the tip in the upper third). Assumed. */
    firstPersonWaitPitch: -0.05,
    firstPersonPitchRate: 2.5,
    /**
     * The bite bell's voice (WebAudio, no files). Light about 1.1 kHz, heavy about 0.7 kHz, below the
     * clicks of rain, crickets and birds; inharmonic partials (ratios to the fundamental); ring times.
     * Not positioned (centred). Each stroke ducks the ambience by `duckDb` for `duckS`: a mixing help,
     * not physics, the same by day and night (PLAN.md section 16, "Câu đáy (Phase 6)").
     */
    bell: {
      lightHz: 1100,
      heavyHz: 700,
      lightDecayS: 0.3,
      heavyDecayS: 0.8,
      partials: [1, 2.76, 5.4] as const,
      partialGains: [1, 0.42, 0.18] as const,
      /** Gain of a stroke at `fullSpeedMs` of tip speed or faster; slower strokes are quieter, down to `minShare`. */
      gain: 0.22,
      fullSpeedMs: 0.15,
      minShare: 0.35,
      /** The clunk: a short dull knock (a low tone plus filtered noise). */
      clunkHz: 190,
      clunkS: 0.09,
      clunkGain: 0.3,
      duckDb: -4,
      duckS: 1.5,
      /** A stroke is never scheduled further ahead than this (a clock that jumped). */
      maxLeadS: 0.25,
      /**
       * A stroke already this late when it reaches the audio is dropped, not played at once: after a
       * hidden tab or a long frame the states pile up, and their strokes would all sound in one burst
       * (seen: 73 at once). While the tab is hidden no frame runs, so the bell does not ring at all;
       * on return only the strokes of the last moment play. Assumed, not playtested.
       */
      staleS: 0.25,
      /** At most this many strokes go to the audio in one frame (the newest kept): a cap behind staleS. Assumed. */
      maxPerDrain: 8,
    },
    /** Other players' bells stay silent: only their rod is drawn. */
    otherBellsEnabled: false,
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
    /**
     * Colour of the dark back: black, so the patch takes away a fixed share (its opacity) of the light
     * the water returns, whatever the light and the exposure. The fish's back blocks what the broken
     * mirror would return; it does not glow a colour of its own. A fixed dark colour (0.01, 0.025, 0.03
     * until 2026-12-09) went through the exposure like everything else and was about as bright as dull
     * overcast water on mornings (contrast run 2026-12-09: 0-19 px against 167-184 px in the afternoon).
     */
    shadowColor: [0, 0, 0] as const,
  },
} as const;

/** Camera settings, third and first person. Presentation only, not balance. */
export const cameraConfig = {
  /** Height above the character's feet that the camera looks at. */
  targetHeightM: 1.45,
  initialDistanceM: 6.5,
  minDistanceM: 2.2,
  maxDistanceM: 16,
  /** Elevation of the camera above the target, radians. Positive looks down. */
  initialPitch: 0.3,
  minPitch: 0.04,
  maxPitch: 1.35,
  /** Radians of orbit per pixel dragged. */
  dragSensitivity: 0.0055,
  /** Zoom factor per wheel notch (100 units of deltaY). */
  zoomStep: 1.12,
  /** The camera stays at least this far above the ground and the water. */
  clearanceM: 0.35,
  /** Samples along the boom when looking for ground in the way. */
  boomSamples: 14,
  /** How fast the boom returns to the wanted length after an obstruction, 1/seconds. */
  boomRelaxRate: 5,
  /** How fast the zoom follows the wheel, 1/seconds. */
  zoomRate: 12,
  fovRadians: 0.9,
  nearM: 0.3,
  farM: 3000,
  /** First-person view (V, or the wheel past the closest zoom). Presentation values, set by eye. */
  firstPerson: {
    /** Eye above the character's feet: the mannequin's eyes, under the hat brim. */
    eyeHeightM: 1.62,
    /** Eye ahead of the head's centre along the character's facing, so the face is behind the near plane. */
    eyeForwardM: 0.14,
    /** Look pitch, radians, positive looks down. Down far enough to see the reel and the hand, up to the sky. */
    initialPitch: 0.18,
    minPitch: -1.2,
    maxPitch: 1.25,
    /** Near plane in first person: the rod butt is about 0.3 m from the eye and must not be clipped. */
    nearM: 0.05,
    /** Look distance used to place the camera's target; any positive value gives the same view. */
    lookDistanceM: 10,
    /** The wheel at the closest third-person zoom enters first person after this much scroll (deltaY units). */
    enterWheelDelta: 60,
    /** Line-break tremble in first person: radians of look direction per unit of strain above the fight camera's threshold. */
    shakeRad: 0.03,
  },
} as const;

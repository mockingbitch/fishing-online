/** Third-person camera settings. Presentation only. */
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
} as const;

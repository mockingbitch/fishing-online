/**
 * Layer bits of the local player's meshes (Babylon layerMask; a camera draws a mesh when
 * their masks share a bit). Shadow maps and other render targets with a mesh list do not
 * check layers, so a mesh left out by a camera still casts its shadow.
 */

/** The own rod hand (forearm and hand): left out by both insets, drawn in both views. */
export const ANGLER_LAYER = 0x1;
/**
 * The own rod, reel handle, rests, painted tip and bell: left out by the float inset (in its way),
 * drawn by the rod tip inset of bottom fishing, which leaves the angler out (Phase 6).
 */
export const ROD_LAYER = 0x4;
/** The own body and head: left out by the float inset and by the main camera in first person. */
export const OWN_BODY_LAYER = 0x2;
/** Babylon's default camera mask. */
export const DEFAULT_CAMERA_LAYERS = 0x0fffffff;

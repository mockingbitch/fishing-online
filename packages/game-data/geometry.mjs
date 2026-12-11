/**
 * Reference geometry of a zone's world, shared by the validator, the client and (mirrored
 * operation for operation) the Go server in services/server/internal/gamedata/geometry.go.
 * docs/design/phase-6-river-step0.md section 1.
 *
 * A world is exactly one of:
 *   - a lake: an axis-aligned ellipse `lake` with a walkable band of `shoreBandM` metres around it;
 *   - a channel: a straight reach `channel` in (s, n) coordinates, s = x - originX along the flow
 *     (0..lengthM), n = z - originZ across it (0 at the near bank, widthM at the far bank). Players
 *     walk where s is in [0, lengthM] and n in walkNM = [n0, n1] (n0 < n1 <= 0). The water is the
 *     open rectangle 0 < s < lengthM, 0 < n < widthM, less the solids (closed rectangles in (s, n)).
 *
 * The lake branches are the functions that lived in validate.mjs before Phase 6, moved verbatim:
 * the lake must keep every bit (R0 of the design).
 *
 * There is no regionAt here: which habitat a point is in is the server's business (invariant 2).
 */

const isObj = (v) => typeof v === 'object' && v !== null && !Array.isArray(v);

/** True when the world is a lake (has a `lake`); otherwise it is a channel. */
export function isLakeWorld(world) {
  return isObj(world) && isObj(world.lake);
}

/** (s, n) of a point in a channel: s along the flow from the upstream end, n across from the near bank. */
export function channelCoords(channel, x, z) {
  return { s: x - channel.originX, n: z - channel.originZ };
}

/**
 * Where a player may stand.
 *
 * Lake: on or outside the shoreline and on or inside the outer edge of the band.
 * Channel: s in [0, lengthM] and n in walkNM, both ends inclusive. NaN is never walkable.
 */
export function isWalkable(world, x, z) {
  if (!isLakeWorld(world)) {
    const { s, n } = channelCoords(world.channel, x, z);
    return s >= 0 && s <= world.channel.lengthM && n >= world.walkNM[0] && n <= world.walkNM[1];
  }
  const { centerX, centerZ, radiusX, radiusZ } = world.lake;
  const dx = x - centerX;
  const dz = z - centerZ;
  // Written as explicit multiplications, in this exact order, so every
  // implementation (JavaScript engines, Go) rounds the same way.
  const sx = dx / radiusX;
  const sz = dz / radiusZ;
  const ox = dx / (radiusX + world.shoreBandM);
  const oz = dz / (radiusZ + world.shoreBandM);
  return sx * sx + sz * sz >= 1 && ox * ox + oz * oz <= 1;
}

/** True when (sM, nM) of a solid contains (s, n); the rectangle is closed. */
function inSolid(solid, s, n) {
  return s >= solid.rect.sM[0] && s <= solid.rect.sM[1] && n >= solid.rect.nM[0] && n <= solid.rect.nM[1];
}

/**
 * Where a float may land.
 *
 * Lake: strictly inside the shoreline. Channel: 0 < s < lengthM, 0 < n < widthM and in no solid.
 * NaN is never in the water.
 */
export function inWater(world, x, z) {
  if (!isLakeWorld(world)) {
    const { s, n } = channelCoords(world.channel, x, z);
    if (!(s > 0 && s < world.channel.lengthM && n > 0 && n < world.channel.widthM)) return false;
    for (const solid of Array.isArray(world.solids) ? world.solids : []) {
      if (inSolid(solid, s, n)) return false;
    }
    return true;
  }
  const dx = (x - world.lake.centerX) / world.lake.radiusX;
  const dz = (z - world.lake.centerZ) / world.lake.radiusZ;
  return dx * dx + dz * dz < 1;
}

/**
 * The axis-aligned box around the water, { minX, minZ, sizeX, sizeZ }: the lake's bounding box,
 * or the channel's rectangle. The server draws ambient fish signs (G2) in it.
 */
export function worldBounds(world) {
  if (!isLakeWorld(world)) {
    const c = world.channel;
    return { minX: c.originX, minZ: c.originZ, sizeX: c.lengthM, sizeZ: c.widthM };
  }
  const l = world.lake;
  return { minX: l.centerX - l.radiusX, minZ: l.centerZ - l.radiusZ, sizeX: 2 * l.radiusX, sizeZ: 2 * l.radiusZ };
}

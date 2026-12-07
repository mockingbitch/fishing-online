import { VertexBuffer } from '@babylonjs/core/Buffers/buffer';
import { Mesh } from '@babylonjs/core/Meshes/mesh';
import type { Scene } from '@babylonjs/core/scene';

/**
 * A tube around a centre line that changes every frame (the rod). Vertices are
 * written straight into two reused arrays and uploaded; nothing is allocated per
 * frame. Positions are in world space, so the mesh itself stays at the origin and is
 * never frustum-culled by its (stale) bounding box.
 */
export class DynamicTube {
  readonly mesh: Mesh;
  private readonly positions: Float32Array;
  private readonly normals: Float32Array;
  private readonly cos: Float32Array;
  private readonly sin: Float32Array;

  /**
   * @param rings  number of points of the centre line
   * @param sides  vertices around the tube
   * @param radius radius at each point of the centre line
   */
  constructor(
    name: string,
    scene: Scene,
    private readonly rings: number,
    private readonly sides: number,
    private readonly radius: (ringIndex: number) => number,
  ) {
    const vertexCount = rings * sides;
    this.positions = new Float32Array(vertexCount * 3);
    this.normals = new Float32Array(vertexCount * 3);
    this.cos = new Float32Array(sides);
    this.sin = new Float32Array(sides);
    for (let k = 0; k < sides; k++) {
      this.cos[k] = Math.cos((k / sides) * Math.PI * 2);
      this.sin[k] = Math.sin((k / sides) * Math.PI * 2);
    }
    const indices: number[] = [];
    for (let i = 0; i < rings - 1; i++) {
      for (let k = 0; k < sides; k++) {
        const a = i * sides + k;
        const b = i * sides + ((k + 1) % sides);
        const c = a + sides;
        const d = b + sides;
        indices.push(a, b, c, b, d, c);
      }
    }
    const mesh = new Mesh(name, scene);
    mesh.setVerticesData(VertexBuffer.PositionKind, this.positions, true);
    mesh.setVerticesData(VertexBuffer.NormalKind, this.normals, true);
    mesh.setIndices(indices);
    mesh.alwaysSelectAsActiveMesh = true;
    mesh.isPickable = false;
    this.mesh = mesh;
  }

  /**
   * @param path x, y, z per ring
   * @param sideX, sideZ a horizontal direction that is never parallel to the tube (the rod's left-right axis)
   */
  update(path: Float32Array, sideX: number, sideZ: number): void {
    const { rings, sides, positions, normals } = this;
    for (let i = 0; i < rings; i++) {
      const prev = Math.max(0, i - 1) * 3;
      const next = Math.min(rings - 1, i + 1) * 3;
      let tx = (path[next] as number) - (path[prev] as number);
      let ty = (path[next + 1] as number) - (path[prev + 1] as number);
      let tz = (path[next + 2] as number) - (path[prev + 2] as number);
      const length = Math.hypot(tx, ty, tz) || 1;
      tx /= length;
      ty /= length;
      tz /= length;
      // n = side made perpendicular to the tangent; b = tangent x n.
      const along = sideX * tx + sideZ * tz;
      let nx = sideX - tx * along;
      let ny = -ty * along;
      let nz = sideZ - tz * along;
      const nLength = Math.hypot(nx, ny, nz) || 1;
      nx /= nLength;
      ny /= nLength;
      nz /= nLength;
      const bx = ty * nz - tz * ny;
      const by = tz * nx - tx * nz;
      const bz = tx * ny - ty * nx;
      const r = this.radius(i);
      const cx = path[i * 3] as number;
      const cy = path[i * 3 + 1] as number;
      const cz = path[i * 3 + 2] as number;
      for (let k = 0; k < sides; k++) {
        const c = this.cos[k] as number;
        const s = this.sin[k] as number;
        const o = (i * sides + k) * 3;
        const ox = nx * c + bx * s;
        const oy = ny * c + by * s;
        const oz = nz * c + bz * s;
        normals[o] = ox;
        normals[o + 1] = oy;
        normals[o + 2] = oz;
        positions[o] = cx + ox * r;
        positions[o + 1] = cy + oy * r;
        positions[o + 2] = cz + oz * r;
      }
    }
    this.mesh.updateVerticesData(VertexBuffer.PositionKind, positions, false, false);
    this.mesh.updateVerticesData(VertexBuffer.NormalKind, normals, false, false);
  }
}

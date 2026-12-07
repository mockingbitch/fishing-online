import { createRng } from './rng';

/**
 * Tileable ripple normal map as RGBA bytes, from a few octaves of wrapped value noise.
 * Pure data, so it needs no GPU; the scene uploads it as a texture.
 */
export function generateWaterNormals(size: number, seed: number, strength = 14): Uint8Array {
  const rng = createRng(seed);
  const octaves = [
    { cells: 6, amp: 1 },
    { cells: 13, amp: 0.55 },
    { cells: 29, amp: 0.28 },
  ].map((o) => ({ ...o, grid: Array.from({ length: o.cells * o.cells }, () => rng()) }));
  const smooth = (u: number) => u * u * (3 - 2 * u);
  const height = new Float32Array(size * size);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let h = 0;
      for (const o of octaves) {
        const fx = (x / size) * o.cells;
        const fy = (y / size) * o.cells;
        const x0 = Math.floor(fx) % o.cells;
        const y0 = Math.floor(fy) % o.cells;
        const x1 = (x0 + 1) % o.cells;
        const y1 = (y0 + 1) % o.cells;
        const ux = smooth(fx - Math.floor(fx));
        const uy = smooth(fy - Math.floor(fy));
        const at = (cx: number, cy: number) => o.grid[cy * o.cells + cx] ?? 0;
        const top = at(x0, y0) * (1 - ux) + at(x1, y0) * ux;
        const bottom = at(x0, y1) * (1 - ux) + at(x1, y1) * ux;
        h += (top * (1 - uy) + bottom * uy) * o.amp;
      }
      height[y * size + x] = h;
    }
  }
  const data = new Uint8Array(size * size * 4);
  const at = (x: number, y: number) => height[((y + size) % size) * size + ((x + size) % size)] ?? 0;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let nx = (at(x - 1, y) - at(x + 1, y)) * strength;
      let ny = (at(x, y - 1) - at(x, y + 1)) * strength;
      const inv = 1 / Math.hypot(nx, ny, 1);
      nx *= inv;
      ny *= inv;
      const i = (y * size + x) * 4;
      data[i] = Math.round((nx * 0.5 + 0.5) * 255);
      data[i + 1] = Math.round((ny * 0.5 + 0.5) * 255);
      data[i + 2] = Math.round((inv * 0.5 + 0.5) * 255);
      data[i + 3] = 255;
    }
  }
  return data;
}

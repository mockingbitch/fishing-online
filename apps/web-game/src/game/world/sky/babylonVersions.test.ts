import corePackage from '@babylonjs/core/package.json';
import materialsPackage from '@babylonjs/materials/package.json';
import { describe, expect, it } from 'vitest';
import appPackage from '../../../../package.json';

describe('Babylon packages', () => {
  it('installs @babylonjs/materials at exactly the version of @babylonjs/core (SkyMaterial is built against core internals)', () => {
    expect(materialsPackage.version).toBe(corePackage.version);
  });

  it('declares both with the same range in package.json', () => {
    expect(appPackage.dependencies['@babylonjs/materials']).toBe(appPackage.dependencies['@babylonjs/core']);
  });
});

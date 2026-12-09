import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { GameLoadBoundary } from './GameLoadBoundary';

describe('GameLoadBoundary', () => {
  it('renders its children while nothing failed', () => {
    expect(renderToStaticMarkup(createElement(GameLoadBoundary, null, createElement('canvas', { id: 'game' })))).toBe('<canvas id="game"></canvas>');
  });

  it('after a failed chunk load shows a Vietnamese message and a reload button instead of nothing', () => {
    const boundary = new GameLoadBoundary({ children: createElement('canvas') });
    boundary.state = GameLoadBoundary.getDerivedStateFromError(new TypeError('Failed to fetch dynamically imported module: /src/ui/GameCanvas.tsx'));
    const html = renderToStaticMarkup(boundary.render() as never);
    expect(html).toContain('data-testid="game-load-error"');
    expect(html).toContain('Không tải được trò chơi');
    expect(html).toContain('Tải lại trang');
    expect(html).not.toContain('<canvas');
  });

  it('a thrown non-Error (undefined) still counts as a failure', () => {
    expect(GameLoadBoundary.getDerivedStateFromError(undefined).error).not.toBeNull();
  });
});

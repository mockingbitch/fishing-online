import { Component, type ErrorInfo, type ReactNode } from 'react';

/** What the player sees when the game's chunk cannot be fetched or the game fails to render. */
export function GameLoadError({ onReload }: { onReload: () => void }) {
  return (
    <main className="login-screen" data-testid="game-load-error" role="alert">
      <div className="login-card">
        <p className="login-error">Không tải được trò chơi. Có thể mạng vừa bị gián đoạn hoặc trò chơi vừa được cập nhật.</p>
        <button type="button" className="login-submit" onClick={onReload}>
          Tải lại trang
        </button>
      </div>
    </main>
  );
}

interface Props {
  children: ReactNode;
  /** Defaults to reloading the page. */
  onReload?: () => void;
}

interface State {
  error: unknown;
}

/**
 * Wraps the lazily loaded game canvas. Without it a failed chunk fetch (network gone, a new
 * deploy removed the old file) unmounts the whole React tree and leaves an empty page.
 */
export class GameLoadBoundary extends Component<Props, State> {
  state: State = { error: null };

  static getDerivedStateFromError(error: unknown): State {
    return { error: error ?? new Error('unknown error') };
  }

  componentDidCatch(error: unknown, info: ErrorInfo): void {
    console.error('[game] the game could not be loaded or rendered:', error, info.componentStack);
  }

  render(): ReactNode {
    if (this.state.error !== null) return <GameLoadError onReload={this.props.onReload ?? (() => window.location.reload())} />;
    return this.props.children;
  }
}

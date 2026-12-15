import type { GameNet } from '../game/startGame';
import { GAME_DATA_SHA256 } from '../net/gameDataVersion';
import { bannerContent, type BannerOptions } from './bannerContent';
import { reloadForUpdate } from './reloadPage';
import { useNetView, useReconnect } from './StatusPanel';

/** Development builds show which game data they embed after a game data refusal. */
const OPTIONS: BannerOptions = { devGameDataSha256: import.meta.env.DEV ? GAME_DATA_SHA256 : null };

/**
 * Tells the player why the character cannot move: positions come from the server, so
 * without a session there is nothing to play. While the connection is being restored
 * by itself it says so; when it gives up it offers Retry; when the seat is played in
 * another tab or device it offers "Play here". When the server refuses this build (protocol
 * version or game data) it offers Reload, never Retry, while the join is tried again sparsely.
 * What it shows is decided by bannerContent (pure, tested); this only draws it.
 */
export function ConnectionBanner({ net }: { net: GameNet | null }) {
  const view = useNetView(net);
  const reconnect = useReconnect(net);
  if (net === null) return null;
  const content = bannerContent(view.state, reconnect, OPTIONS);
  if (content === null) return null;
  return (
    <div className="connection-banner" role="status" data-testid="connection-banner" data-state={content.state} data-reason={content.reason ?? undefined}>
      <strong>{content.title}</strong>
      {content.line !== null && <span>{content.line}</span>}
      {content.detail !== null && <small>{content.detail}</small>}
      {content.devLine !== null && <small data-testid="dev-game-data">{content.devLine}</small>}
      {content.actions.includes('reload') && (
        <button type="button" data-testid="reload" onClick={reloadForUpdate}>
          Reload
        </button>
      )}
      {content.actions.includes('retry') && (
        <button type="button" data-testid="retry" onClick={net.retry}>
          Retry
        </button>
      )}
      {content.actions.includes('play-here') && (
        <button type="button" data-testid="play-here" onClick={net.playHere}>
          Play here
        </button>
      )}
    </div>
  );
}

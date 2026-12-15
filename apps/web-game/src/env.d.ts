/** Version from package.json, injected by Vite (see vite.config.ts). */
declare const __APP_VERSION__: string;

/**
 * Hash of the game data this client was built with (scripts/gameDataHashPlugin.mjs): lowercase hex,
 * 64 characters, sent in JoinSession.game_data_sha256. Read it through src/net/gameDataVersion.ts.
 */
declare module 'virtual:ufj-game-data-hash' {
  const gameDataSha256: string;
  export default gameDataSha256;
}

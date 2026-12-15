import type { Plugin } from 'vite';

/** Id of the virtual module whose default export is the game data hash (lowercase hex, 64 characters). */
export declare const GAME_DATA_HASH_MODULE: 'virtual:ufj-game-data-hash';
/** File name of the hash in the build output (dist/game-data.sha256). */
export declare const GAME_DATA_HASH_FILE: 'game-data.sha256';
/** Provides virtual:ufj-game-data-hash and, in a build, emits dist/game-data.sha256. */
export declare function gameDataHashPlugin(): Plugin;

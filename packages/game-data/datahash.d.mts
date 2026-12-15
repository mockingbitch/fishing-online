/** The data files in hash order, without .json. */
export declare const HASH_FILES: readonly ['species', 'gear', 'zones', 'fishing', 'progression'];
/** First line of the hash manifest. */
export declare const MANIFEST_HEADER: string;
/** Hash of the five data files given as raw bytes, keyed by name without .json; lowercase hex, 64 characters. */
export declare function hashDataFiles(files: Record<string, Uint8Array>): string;
/** Hash of the five data files in a directory; lowercase hex, 64 characters. */
export declare function hashDataDir(dir: string): string;

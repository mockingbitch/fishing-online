-- 0003_game_data_hash: the game data a session ran on
-- (docs/design/phase-7-game-data-version.md section 7.3).
-- A session is one run of one room in one process, so the hash of its game
-- data (gamedata.Data.Hash) never changes within it; a catch finds it through
-- session_id. NULL for the sessions written before this migration, and for a
-- record without a hash (a programming error the server logs; the fish is
-- kept rather than refused by the CHECK).
ALTER TABLE game_sessions ADD COLUMN game_data_sha256 text
  CHECK (game_data_sha256 ~ '^[0-9a-f]{64}$');

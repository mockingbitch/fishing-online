-- 0001_init: the three MVP tables of PLAN.md section 9.
--
-- Identifiers of species, gear, fishing methods and locations are the string
-- ids used by packages/game-data. Those definitions live in config files, not
-- in the database, so they are plain text here and carry no foreign key.

CREATE TABLE users (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    display_name text        NOT NULL CHECK (display_name <> ''),
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- One row per room instance: a fishing area that players join together.
CREATE TABLE game_sessions (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    location_id text        NOT NULL CHECK (location_id <> ''),
    started_at  timestamptz NOT NULL DEFAULT now(),
    ended_at    timestamptz,
    CHECK (ended_at IS NULL OR ended_at >= started_at)
);

-- Columns follow PLAN.md section 9.2. Only the server writes this table.
-- caught_at has no default: the server passes the time of the catch, which is
-- not the time the row happens to be written.
CREATE TABLE catch_records (
    id                bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    player_id         uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    session_id        uuid        NOT NULL REFERENCES game_sessions (id) ON DELETE RESTRICT,
    fish_species_id   text        NOT NULL CHECK (fish_species_id <> ''),
    weight            integer     NOT NULL CHECK (weight > 0),
    length            integer     NOT NULL CHECK (length > 0),
    bait_id           text        NOT NULL CHECK (bait_id <> ''),
    rod_id            text        NOT NULL CHECK (rod_id <> ''),
    reel_id           text        NOT NULL CHECK (reel_id <> ''),
    fishing_method    text        NOT NULL CHECK (fishing_method <> ''),
    location_id       text        NOT NULL CHECK (location_id <> ''),
    caught_at         timestamptz NOT NULL,
    validation_status text        NOT NULL CHECK (validation_status <> '')
);

COMMENT ON COLUMN catch_records.weight IS 'grams';
COMMENT ON COLUMN catch_records.length IS 'millimetres';

-- A player's catch history, newest first.
CREATE INDEX catch_records_player_caught_idx ON catch_records (player_id, caught_at DESC);
-- Catches of one session; also backs the foreign key.
CREATE INDEX catch_records_session_idx ON catch_records (session_id);

-- +goose Up
CREATE EXTENSION IF NOT EXISTS btree_gist;
CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text UNIQUE NOT NULL,
    password_hash text NOT NULL,
    admin boolean NOT NULL DEFAULT false
);
CREATE TABLE rooms (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text UNIQUE NOT NULL CHECK (length(trim(name)) BETWEEN 1 AND 100),
    capacity integer NOT NULL CHECK (capacity BETWEEN 1 AND 10000),
    active boolean NOT NULL DEFAULT true
);
CREATE TABLE bookings (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    room_id bigint NOT NULL REFERENCES rooms,
    user_id bigint NOT NULL REFERENCES users,
    title text NOT NULL CHECK (length(trim(title)) BETWEEN 1 AND 150),
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'confirmed' CHECK (status IN ('confirmed','checked_in','cancelled','released')),
    series_id uuid,
    revision integer NOT NULL DEFAULT 1,
    CHECK (ends_at > starts_at),
    CONSTRAINT room_overlap EXCLUDE USING gist
        (room_id WITH =, tstzrange(starts_at,ends_at,'[)') WITH &&)
        WHERE (status IN ('confirmed','checked_in'))
);
CREATE INDEX owner_history ON bookings (user_id,starts_at DESC,id DESC);
CREATE INDEX booking_timeline ON bookings (starts_at DESC,id DESC);
CREATE TABLE notifications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    booking_id bigint NOT NULL REFERENCES bookings,
    user_id bigint NOT NULL REFERENCES users,
    event text NOT NULL,
    revision integer NOT NULL,
    starts_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (booking_id,revision,event)
);
CREATE INDEX inbox ON notifications (user_id,id DESC);

-- +goose Down
DROP TABLE notifications, bookings, rooms, users;

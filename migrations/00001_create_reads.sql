-- +goose Up
CREATE TABLE reads (
    id         TEXT             PRIMARY KEY,
    plate      TEXT             NOT NULL,
    ts         TIMESTAMPTZ      NOT NULL,
    camera_id  TEXT             NOT NULL,
    lat        DOUBLE PRECISION NOT NULL CONSTRAINT reads_lat_range CHECK (lat BETWEEN -90 AND 90),
    lon        DOUBLE PRECISION NOT NULL CONSTRAINT reads_lon_range CHECK (lon BETWEEN -180 AND 180),
    confidence DOUBLE PRECISION NOT NULL CONSTRAINT reads_confidence_range CHECK (confidence BETWEEN 0 AND 1)
);

-- Serves GET /reads: equality on plate, range and ORDER BY on ts.
CREATE INDEX reads_plate_ts_idx ON reads (plate, ts);

-- +goose Down
DROP TABLE reads;

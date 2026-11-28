CREATE TABLE IF NOT EXISTS fx_rates (
    day      TEXT NOT NULL,
    currency TEXT NOT NULL,
    per_eur  REAL NOT NULL,
    PRIMARY KEY (day, currency)
);

CREATE TABLE IF NOT EXISTS opendata_meta (
    key        TEXT PRIMARY KEY,
    updated_at TEXT NOT NULL
);

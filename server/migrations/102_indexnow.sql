-- Addresses already announced through IndexNow (Bing and others), so each is
-- sent once when it appears, again when it changes, and once more when it goes.
-- version is the change marker it was last sent with.
CREATE TABLE indexnow_urls (
    url          TEXT PRIMARY KEY,
    version      TEXT NOT NULL,
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

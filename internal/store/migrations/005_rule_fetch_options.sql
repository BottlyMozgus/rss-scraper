-- 005 per-rule fetch options: fetch mode ("" or "http" = plain HTTP,
-- "browser" = headless Chromium) and extra request headers stored
-- newline-separated as "Name: value" lines.
ALTER TABLE site_rules ADD COLUMN fetch_mode TEXT NOT NULL DEFAULT '';
ALTER TABLE site_rules ADD COLUMN request_headers TEXT NOT NULL DEFAULT '';

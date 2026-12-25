-- 006 thumbnails and favicons: items.image_url is the article's lead image
-- (source-feed image first, else the extracted page's), feeds.icon_url the
-- source site's icon. Both are absolute http(s) URLs or ''.
ALTER TABLE items ADD COLUMN image_url TEXT NOT NULL DEFAULT '';
ALTER TABLE feeds ADD COLUMN icon_url TEXT NOT NULL DEFAULT '';

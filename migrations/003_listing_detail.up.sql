-- Listing detail fields from idle.pc.detail enrich

ALTER TABLE `radar_listings`
    ADD COLUMN `description` TEXT NULL AFTER `title`,
    ADD COLUMN `condition_label` VARCHAR(100) NOT NULL DEFAULT '' AFTER `category`,
    ADD COLUMN `original_price` DOUBLE NOT NULL DEFAULT 0 AFTER `price`,
    ADD COLUMN `image_urls` TEXT NULL AFTER `image_url`,
    ADD COLUMN `detail_fetched_at` DATETIME NULL AFTER `first_seen_at`;

-- Intentionally a no-op: the original bucket host is environment-specific and not recorded,
-- and the same-origin paths stay valid while CloudFront serves /artists/profiles/*.
-- To roll back the bucket to public reads, restore the URLs from the pre-migrate snapshot.
SELECT 1;

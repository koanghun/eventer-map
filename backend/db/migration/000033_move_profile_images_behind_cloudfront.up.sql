-- The media bucket is no longer public: images are served by CloudFront at /artists/profiles/*.
-- Rewrite direct S3 URLs (https://<bucket>.s3.<region>.amazonaws.com/artists/profiles/<key>)
-- into same-origin paths (/artists/profiles/<key>), which the frontend resolves against its origin.
UPDATE artists
SET profile_image_url = regexp_replace(
        profile_image_url,
        '^https://[^/]+\.s3\.[^/]+\.amazonaws\.com/(artists/profiles/[^?#]+).*$',
        '/\1')
WHERE profile_image_url ~ '^https://[^/]+\.s3\.[^/]+\.amazonaws\.com/artists/profiles/';

UPDATE modification_requests
SET proposed_data = jsonb_set(
        proposed_data,
        '{profileImageUrl}',
        to_jsonb(regexp_replace(
            proposed_data->>'profileImageUrl',
            '^https://[^/]+\.s3\.[^/]+\.amazonaws\.com/(artists/profiles/[^?#]+).*$',
            '/\1')))
WHERE proposed_data->>'profileImageUrl' ~ '^https://[^/]+\.s3\.[^/]+\.amazonaws\.com/artists/profiles/';

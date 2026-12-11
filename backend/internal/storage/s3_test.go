package storage

import "testing"

func TestExtractObjectKey(t *testing.T) {
	s := &S3Storage{
		bucketName:    "my-media-bucket",
		region:        "ap-northeast-1",
		publicBaseURL: "https://cdn.example.com",
	}

	cases := []struct {
		name    string
		url     string
		prefix  string
		wantKey string
		wantOK  bool
	}{
		{
			name:    "valid default S3 URL",
			url:     "https://my-media-bucket.s3.ap-northeast-1.amazonaws.com/artists/profiles/abc-123.png",
			wantKey: "artists/profiles/abc-123.png",
			wantOK:  true,
		},
		{
			name:    "valid publicBaseURL",
			url:     "https://cdn.example.com/artists/profiles/abc-123.jpg",
			wantKey: "artists/profiles/abc-123.jpg",
			wantOK:  true,
		},
		{
			name:    "same-origin path from migration 000033",
			url:     "/artists/profiles/abc-123.jpg",
			wantKey: "artists/profiles/abc-123.jpg",
			wantOK:  true,
		},
		{
			name:   "protocol-relative URL ignored",
			url:    "//other.example.com/artists/profiles/abc-123.png",
			wantOK: false,
		},
		{
			name:   "external URL ignored",
			url:    "https://other.example.com/artists/profiles/abc-123.png",
			wantOK: false,
		},
		{
			name:   "wrong key prefix ignored",
			url:    "https://my-media-bucket.s3.ap-northeast-1.amazonaws.com/events/posters/abc.png",
			wantOK: false,
		},
		{
			name:    "user avatar under its own prefix",
			url:     "https://cdn.example.com/users/profiles/abc-123.jpg",
			prefix:  userProfilePrefix,
			wantKey: "users/profiles/abc-123.jpg",
			wantOK:  true,
		},
		{
			name:   "artist image never deleted as a user avatar",
			url:    "https://cdn.example.com/artists/profiles/abc-123.jpg",
			prefix: userProfilePrefix,
			wantOK: false,
		},
		{
			name:   "path traversal rejected",
			url:    "https://my-media-bucket.s3.ap-northeast-1.amazonaws.com/artists/profiles/../secret.txt",
			wantOK: false,
		},
		{
			name:   "empty directory key rejected",
			url:    "https://my-media-bucket.s3.ap-northeast-1.amazonaws.com/artists/profiles/",
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prefix := tc.prefix
			if prefix == "" {
				prefix = artistProfilePrefix
			}
			gotKey, gotOK := s.extractObjectKey(tc.url, prefix)
			if gotOK != tc.wantOK || gotKey != tc.wantKey {
				t.Fatalf("extractObjectKey(%q, %q) = (%q, %v), want (%q, %v)", tc.url, prefix, gotKey, gotOK, tc.wantKey, tc.wantOK)
			}
		})
	}
}

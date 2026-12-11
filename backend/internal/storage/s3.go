package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
)

// Uploader defines the interface for uploading/deleting artist profile images.
type Uploader interface {
	UploadArtistProfileImage(ctx context.Context, body io.Reader, contentType string) (string, error)
	DeleteArtistProfileImageByURL(ctx context.Context, imageURL string) error
}

// UserImageStore defines the interface for uploading/deleting user avatars.
type UserImageStore interface {
	UploadUserProfileImage(ctx context.Context, jpegBody io.Reader) (string, error)
	DeleteUserProfileImageByURL(ctx context.Context, imageURL string) error
}

// S3Storage implements Uploader and UserImageStore using AWS S3.
type S3Storage struct {
	client        *s3.Client
	bucketName    string
	region        string
	publicBaseURL string
}

// NewS3StorageFromEnv initializes an S3Storage instance from environment variables.
// Required: S3_MEDIA_BUCKET (or AWS_S3_BUCKET).
// Optional: AWS_REGION (defaults to ap-northeast-1), S3_PUBLIC_BASE_URL.
func NewS3StorageFromEnv(ctx context.Context) (*S3Storage, error) {
	bucketName := strings.TrimSpace(os.Getenv("S3_MEDIA_BUCKET"))
	if bucketName == "" {
		bucketName = strings.TrimSpace(os.Getenv("AWS_S3_BUCKET"))
	}
	if bucketName == "" {
		return nil, nil
	}

	region := strings.TrimSpace(os.Getenv("AWS_REGION"))
	if region == "" {
		region = strings.TrimSpace(os.Getenv("AWS_DEFAULT_REGION"))
	}
	if region == "" {
		region = "ap-northeast-1"
	}

	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	var s3Opts []func(*s3.Options)
	if endpoint := strings.TrimSpace(os.Getenv("S3_ENDPOINT_URL")); endpoint != "" {
		s3Opts = append(s3Opts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(endpoint)
			o.UsePathStyle = true
		})
	}

	client := s3.NewFromConfig(cfg, s3Opts...)
	publicBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("S3_PUBLIC_BASE_URL")), "/")

	return &S3Storage{
		client:        client,
		bucketName:    bucketName,
		region:        region,
		publicBaseURL: publicBaseURL,
	}, nil
}

const (
	artistProfilePrefix = "artists/profiles/"
	userProfilePrefix   = "users/profiles/"
)

// UploadArtistProfileImage uploads the original profile image stream to S3 and returns its S3 URL.
func (s *S3Storage) UploadArtistProfileImage(ctx context.Context, body io.Reader, contentType string) (string, error) {
	var ext string
	switch contentType {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	default:
		return "", fmt.Errorf("unsupported content type: %s", contentType)
	}
	return s.put(ctx, artistProfilePrefix, ext, contentType, body)
}

// UploadUserProfileImage uploads an already re-encoded JPEG avatar and returns its URL.
func (s *S3Storage) UploadUserProfileImage(ctx context.Context, jpegBody io.Reader) (string, error) {
	return s.put(ctx, userProfilePrefix, ".jpg", "image/jpeg", jpegBody)
}

func (s *S3Storage) put(ctx context.Context, prefix, ext, contentType string, body io.Reader) (string, error) {
	if s == nil || s.client == nil || s.bucketName == "" {
		return "", fmt.Errorf("S3 storage is not configured (set S3_MEDIA_BUCKET)")
	}

	// Generate an unpredictable UUID key so user filenames are never trusted in paths.
	objectKey := prefix + uuid.NewString() + ext

	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucketName),
		Key:         aws.String(objectKey),
		Body:        body,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload image to S3: %w", err)
	}

	if s.publicBaseURL != "" {
		return fmt.Sprintf("%s/%s", s.publicBaseURL, objectKey), nil
	}

	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com/%s", s.bucketName, s.region, objectKey), nil
}

func (s *S3Storage) extractObjectKey(imageURL, keyPrefix string) (string, bool) {
	if s == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(imageURL)
	if trimmed == "" {
		return "", false
	}

	var prefixes []string
	if s.publicBaseURL != "" {
		prefixes = append(prefixes, strings.TrimRight(s.publicBaseURL, "/")+"/")
	}
	if s.bucketName != "" && s.region != "" {
		prefixes = append(prefixes, fmt.Sprintf("https://%s.s3.%s.amazonaws.com/", s.bucketName, s.region))
	}
	// Same-origin paths written by migration 000033 for images uploaded before CloudFront served them.
	prefixes = append(prefixes, "/")

	for _, prefix := range prefixes {
		if !strings.HasPrefix(trimmed, prefix) {
			continue
		}
		key := strings.TrimPrefix(trimmed, prefix)
		if idx := strings.IndexAny(key, "?#"); idx >= 0 {
			key = key[:idx]
		}
		if strings.HasPrefix(key, keyPrefix) &&
			!strings.Contains(key, "..") &&
			len(key) > len(keyPrefix) {
			return key, true
		}
	}

	return "", false
}

// DeleteArtistProfileImageByURL removes an S3 object previously uploaded to artists/profiles/ if it matches this bucket.
func (s *S3Storage) DeleteArtistProfileImageByURL(ctx context.Context, imageURL string) error {
	return s.deleteByURL(ctx, imageURL, artistProfilePrefix)
}

// DeleteUserProfileImageByURL removes an S3 object previously uploaded to users/profiles/ if it matches this bucket.
func (s *S3Storage) DeleteUserProfileImageByURL(ctx context.Context, imageURL string) error {
	return s.deleteByURL(ctx, imageURL, userProfilePrefix)
}

func (s *S3Storage) deleteByURL(ctx context.Context, imageURL, keyPrefix string) error {
	if s == nil || s.client == nil || s.bucketName == "" {
		return nil
	}
	objectKey, ok := s.extractObjectKey(imageURL, keyPrefix)
	if !ok {
		return nil
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return fmt.Errorf("failed to delete image from S3: %w", err)
	}
	return nil
}

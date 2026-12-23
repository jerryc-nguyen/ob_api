package service_test

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/uploads/service"
	"ob_v2/api/internal/modules/uploads/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type fakePresigner struct {
	url string
	err error
}

func (f *fakePresigner) PresignPutObject(_ context.Context, key, contentType string, expires time.Duration) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.url != "" {
		return f.url, nil
	}
	return "https://sgp1.digitaloceanspaces.com/bucket/" + key + "?X-Amz-Signature=abc", nil
}

type fakeQuerier struct {
	upsertParams gen.UpsertUploadedImageParams
	upsertResult gen.UploadedImage
	upsertErr    error

	attachCalls []gen.AttachUploadedImagesParams
	attachErr   error

	orphanCalls []gen.MarkOrphanedUploadedImagesParams
	orphanErr   error
}

func (f *fakeQuerier) UpsertUploadedImage(_ context.Context, arg gen.UpsertUploadedImageParams) (gen.UploadedImage, error) {
	f.upsertParams = arg
	if f.upsertErr != nil {
		return gen.UploadedImage{}, f.upsertErr
	}
	if f.upsertResult.ID == 0 {
		f.upsertResult = gen.UploadedImage{
			ID:     123,
			UserID: arg.UserID,
			Folder: arg.Folder,
			S3Key:  arg.S3Key,
			S3Url:  arg.S3Url,
			Width:  arg.Width,
			Height: arg.Height,
			Status: "pending",
		}
	}
	return f.upsertResult, nil
}

func (f *fakeQuerier) AttachUploadedImages(_ context.Context, arg gen.AttachUploadedImagesParams) error {
	f.attachCalls = append(f.attachCalls, arg)
	return f.attachErr
}

func (f *fakeQuerier) ListAttachedUploadIDs(_ context.Context, _ gen.ListAttachedUploadIDsParams) ([]int64, error) {
	return nil, nil
}

func (f *fakeQuerier) MarkOrphanedUploadedImages(_ context.Context, arg gen.MarkOrphanedUploadedImagesParams) error {
	f.orphanCalls = append(f.orphanCalls, arg)
	return f.orphanErr
}

func TestSignS3_ValidRequest(t *testing.T) {
	q := &fakeQuerier{}
	svc := service.New(q, nil, &fakePresigner{}, "https://cdn.example.com/")
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 42})

	res, err := svc.SignS3(ctx, service.SignS3Input{
		Folder:      "review_images",
		FileName:    "my cover.jpg",
		ContentType: "image/jpeg",
		FileSize:    140733,
	})
	require.NoError(t, err)
	require.Regexp(t, regexp.MustCompile(`^ob/42/review_images/.+_[0-9a-f]{6}\.jpg$`), res.S3Key)
	require.Equal(t, "https://cdn.example.com/"+res.S3Key, res.S3URL)
	require.Contains(t, res.SignedURL, res.S3Key)
	require.Equal(t, map[string]string{
		"Content-Type": "image/jpeg",
		"x-amz-acl":    "public-read",
	}, res.Headers)
}

func TestSignS3_RejectsInvalidFolderMimeOrSize(t *testing.T) {
	q := &fakeQuerier{}
	svc := service.New(q, nil, &fakePresigner{}, "https://cdn.example.com")
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 42})

	cases := []struct {
		name  string
		input service.SignS3Input
	}{
		{
			name: "unknown folder",
			input: service.SignS3Input{
				Folder:      "avatars",
				FileName:    "a.jpg",
				ContentType: "image/jpeg",
				FileSize:    1024,
			},
		},
		{
			name: "disallowed mime",
			input: service.SignS3Input{
				Folder:      "review_images",
				FileName:    "doc.pdf",
				ContentType: "application/pdf",
				FileSize:    1024,
			},
		},
		{
			name: "file too large",
			input: service.SignS3Input{
				Folder:      "review_images",
				FileName:    "big.jpg",
				ContentType: "image/jpeg",
				FileSize:    10*1024*1024 + 1,
			},
		},
		{
			name: "zero file size",
			input: service.SignS3Input{
				Folder:      "review_images",
				FileName:    "empty.jpg",
				ContentType: "image/jpeg",
				FileSize:    0,
			},
		},
		{
			name: "negative file size",
			input: service.SignS3Input{
				Folder:      "review_images",
				FileName:    "neg.jpg",
				ContentType: "image/jpeg",
				FileSize:    -5,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.SignS3(ctx, tc.input)
			require.Error(t, err)
			appErr, ok := apperr.As(err)
			require.True(t, ok)
			require.Equal(t, apperr.KindValidation, appErr.Kind)
		})
	}
}

func TestSignS3_UnconfiguredReturnsUnavailable(t *testing.T) {
	q := &fakeQuerier{}
	svc := service.New(q, nil, nil, "")
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 42})

	_, err := svc.SignS3(ctx, service.SignS3Input{
		Folder:      "review_images",
		FileName:    "photo.jpg",
		ContentType: "image/jpeg",
		FileSize:    1024,
	})
	require.Error(t, err)
	appErr, ok := apperr.As(err)
	require.True(t, ok)
	require.Equal(t, apperr.KindServiceUnavailable, appErr.Kind)
}

func TestTrackUploadedURL_RejectsCrossUserKeyAndHostMismatch(t *testing.T) {
	q := &fakeQuerier{}
	svc := service.New(q, nil, &fakePresigner{}, "https://cdn.example.com")
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 42})

	// Cross-user key
	_, err := svc.TrackUploadedURL(ctx, service.TrackUploadedURLInput{
		S3Key:       "ob/99/review_images/photo_a1b2c3.jpg",
		S3URL:       "https://cdn.example.com/ob/99/review_images/photo_a1b2c3.jpg",
		FileName:    "photo.jpg",
		FileSize:    1024,
		ContentType: "image/jpeg",
		Width:       800,
		Height:      600,
	})
	require.Error(t, err)
	var appErr *apperr.AppError
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperr.KindForbidden, appErr.Kind)

	// Host mismatch
	_, err = svc.TrackUploadedURL(ctx, service.TrackUploadedURLInput{
		S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
		S3URL:       "https://evil.example.com/ob/42/review_images/photo_a1b2c3.jpg",
		FileName:    "photo.jpg",
		FileSize:    1024,
		ContentType: "image/jpeg",
		Width:       800,
		Height:      600,
	})
	require.Error(t, err)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, apperr.KindValidation, appErr.Kind)

	// Valid request succeeds
	res, err := svc.TrackUploadedURL(ctx, service.TrackUploadedURLInput{
		S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
		S3URL:       "https://cdn.example.com/ob/42/review_images/photo_a1b2c3.jpg",
		FileName:    "photo.jpg",
		FileSize:    1024,
		ContentType: "image/jpeg",
		Width:       800,
		Height:      600,
	})
	require.NoError(t, err)
	require.Equal(t, int64(123), res.ID)
	require.Equal(t, "review_images", q.upsertParams.Folder)
}

func TestTrackUploadedURL_RejectsInvalidMetadataBounds(t *testing.T) {
	q := &fakeQuerier{}
	svc := service.New(q, nil, &fakePresigner{}, "https://cdn.example.com")
	ctx := contracts.WithActor(context.Background(), contracts.Actor{UserID: 42})

	cases := []struct {
		name  string
		input service.TrackUploadedURLInput
	}{
		{
			name: "negative file size",
			input: service.TrackUploadedURLInput{
				S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
				S3URL:       "https://cdn.example.com/ob/42/review_images/photo_a1b2c3.jpg",
				FileName:    "photo.jpg",
				FileSize:    -1,
				ContentType: "image/jpeg",
				Width:       800,
				Height:      600,
			},
		},
		{
			name: "file size exceeds max",
			input: service.TrackUploadedURLInput{
				S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
				S3URL:       "https://cdn.example.com/ob/42/review_images/photo_a1b2c3.jpg",
				FileName:    "photo.jpg",
				FileSize:    service.MaxUploadSize + 1,
				ContentType: "image/jpeg",
				Width:       800,
				Height:      600,
			},
		},
		{
			name: "disallowed content type",
			input: service.TrackUploadedURLInput{
				S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
				S3URL:       "https://cdn.example.com/ob/42/review_images/photo_a1b2c3.jpg",
				FileName:    "photo.svg",
				FileSize:    1024,
				ContentType: "image/svg+xml",
				Width:       800,
				Height:      600,
			},
		},
		{
			name: "negative width",
			input: service.TrackUploadedURLInput{
				S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
				S3URL:       "https://cdn.example.com/ob/42/review_images/photo_a1b2c3.jpg",
				FileName:    "photo.jpg",
				FileSize:    1024,
				ContentType: "image/jpeg",
				Width:       -10,
				Height:      600,
			},
		},
		{
			name: "negative height",
			input: service.TrackUploadedURLInput{
				S3Key:       "ob/42/review_images/photo_a1b2c3.jpg",
				S3URL:       "https://cdn.example.com/ob/42/review_images/photo_a1b2c3.jpg",
				FileName:    "photo.jpg",
				FileSize:    1024,
				ContentType: "image/jpeg",
				Width:       800,
				Height:      -5,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.TrackUploadedURL(ctx, tc.input)
			require.Error(t, err)
			appErr, ok := apperr.As(err)
			require.True(t, ok)
			require.Equal(t, apperr.KindValidation, appErr.Kind)
		})
	}
}

func TestSyncAttachments_AttachesAndMarksOrphans(t *testing.T) {
	q := &fakeQuerier{}
	svc := service.New(q, nil, &fakePresigner{}, "https://cdn.example.com")

	err := svc.SyncAttachments(context.Background(), nil, 42, "Review", 77, []int64{10, 20, 10, 0, -1})
	require.NoError(t, err)

	require.Len(t, q.attachCalls, 1)
	require.Equal(t, int64(42), q.attachCalls[0].UserID)
	require.Equal(t, "Review", *q.attachCalls[0].AttachableType)
	require.Equal(t, int64(77), *q.attachCalls[0].AttachableID)
	require.Equal(t, []int64{10, 20}, q.attachCalls[0].Column4)

	require.Len(t, q.orphanCalls, 1)
	require.Equal(t, []int64{10, 20}, q.orphanCalls[0].Column4)

	// Empty uploadIDs must pass non-nil []int64{} to MarkOrphanedUploadedImages and skip AttachUploadedImages
	q2 := &fakeQuerier{}
	svc2 := service.New(q2, nil, &fakePresigner{}, "https://cdn.example.com")
	err = svc2.SyncAttachments(context.Background(), nil, 42, "Review", 77, nil)
	require.NoError(t, err)
	require.Empty(t, q2.attachCalls)
	require.Len(t, q2.orphanCalls, 1)
	require.NotNil(t, q2.orphanCalls[0].Column4)
	require.Empty(t, q2.orphanCalls[0].Column4)
}

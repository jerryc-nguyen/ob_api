package uploads

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"ob_v2/api/internal/config"
)

type s3Presigner struct {
	client *s3.PresignClient
	bucket string
}

func newS3Presigner(cfg config.Config) *s3Presigner {
	if !cfg.HasDOSpaces() {
		return nil
	}

	client := s3.New(s3.Options{
		Region:       cfg.DOSpacesRegion,
		BaseEndpoint: aws.String(cfg.DOSpacesEndpoint),
		Credentials:  credentials.NewStaticCredentialsProvider(cfg.DOSpacesAccessKey, cfg.DOSpacesSecretKey, ""),
	})

	return &s3Presigner{
		client: s3.NewPresignClient(client),
		bucket: cfg.DOSpacesBucket,
	}
}

func (p *s3Presigner) PresignPutObject(ctx context.Context, key, contentType string, expires time.Duration) (string, error) {
	out, err := p.client.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(p.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
		ACL:         types.ObjectCannedACLPublicRead,
	}, s3.WithPresignExpires(expires))
	if err != nil {
		return "", err
	}
	return out.URL, nil
}

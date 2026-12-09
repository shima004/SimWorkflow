package storage

import (
	"context"
	"errors"
	"math"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Usage struct {
	ObjectCount int64 `json:"objectCount"`
	SizeBytes   int64 `json:"sizeBytes"`
}

// Usage totals current object sizes under a prefix without downloading objects.
func (s *Store) Usage(ctx context.Context, prefix string) (Usage, error) {
	input := &s3.ListObjectsV2Input{Bucket: aws.String(s.Bucket)}
	if prefix != "" {
		input.Prefix = aws.String(prefix)
	}
	var usage Usage
	pages := s3.NewListObjectsV2Paginator(s.Client, input)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return Usage{}, safeError(err)
		}
		for _, entry := range page.Contents {
			if entry.Size == nil || *entry.Size < 0 {
				return Usage{}, errors.New("S3 returned an invalid object size")
			}
			if *entry.Size > math.MaxInt64-usage.SizeBytes {
				return Usage{}, errors.New("S3 usage exceeds the supported byte count")
			}
			usage.ObjectCount++
			usage.SizeBytes += *entry.Size
		}
	}
	return usage, nil
}

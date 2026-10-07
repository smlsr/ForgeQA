package objstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	// s3PartSize is the multipart part size, the smallest S3 allows. The
	// uploader holds one part at a time, so an upload of any size costs about
	// this much memory.
	s3PartSize     = 5 << 20
	defaultRegion  = "us-east-1"
	s3NotFoundCode = http.StatusNotFound
)

// S3Config configures the S3-API store.
type S3Config struct {
	// Endpoint is QA_OBJSTORE_ENDPOINT, for example http://minio:9000. Empty
	// means AWS S3 itself.
	Endpoint string
	// Bucket is the evidence bucket.
	Bucket string
	// Region defaults to us-east-1, which MinIO accepts.
	Region string
	// AccessKey and SecretKey are the resolved secrets. Both empty falls back
	// to the AWS default credential chain.
	AccessKey, SecretKey string
	// PageSize is how many keys List returns per page; zero is DefaultPageSize.
	PageSize int
	// HTTPClient overrides the HTTP client, for tests.
	HTTPClient aws.HTTPClient
}

// S3 is the Store of any S3 API: AWS S3, MinIO, or a compatible service.
type S3 struct {
	cfg      S3Config
	client   *s3.Client
	presign  *s3.PresignClient
	uploader *manager.Uploader
}

var _ Store = (*S3)(nil)

// NewS3 builds the client. It makes no network call.
func NewS3(ctx context.Context, cfg S3Config) (*S3, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("%w: QA_OBJSTORE_BUCKET is empty", ports.ErrInvalid)
	}
	if (cfg.AccessKey == "") != (cfg.SecretKey == "") {
		return nil, fmt.Errorf("%w: the s3 access key and secret key must be set together", ports.ErrInvalid)
	}
	if cfg.Region == "" {
		cfg.Region = defaultRegion
	}
	if cfg.PageSize <= 0 {
		cfg.PageSize = DefaultPageSize
	}
	opts := s3.Options{
		Region:       cfg.Region,
		UsePathStyle: true,
		HTTPClient:   cfg.HTTPClient,
	}
	if cfg.Endpoint != "" {
		opts.BaseEndpoint = aws.String(cfg.Endpoint)
	}
	if cfg.AccessKey != "" {
		opts.Credentials = credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, "")
	} else {
		loaded, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.Region))
		if err != nil {
			return nil, fmt.Errorf("objstore s3: credentials: %w", err)
		}
		opts.Credentials = loaded.Credentials
	}
	client := s3.New(opts)
	return &S3{
		cfg:     cfg,
		client:  client,
		presign: s3.NewPresignClient(client),
		uploader: manager.NewUploader(client, func(u *manager.Uploader) {
			u.PartSize = s3PartSize
			u.Concurrency = 1
		}),
	}, nil
}

func isNotFound(err error) bool {
	var re *awshttp.ResponseError
	return errors.As(err, &re) && re.HTTPStatusCode() == s3NotFoundCode
}

// Put implements Store. The body is streamed in 5 MiB parts; size is only
// checked, never used to buffer.
func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (Object, error) {
	if err := ValidKey(key); err != nil {
		return Object{}, err
	}
	if contentType == "" {
		contentType = ContentType(key)
	}
	h := NewHasher(r)
	_, err := s.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.cfg.Bucket),
		Key:         aws.String(key),
		Body:        h,
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return Object{}, fmt.Errorf("objstore s3: put %s: %w", key, err)
	}
	if size >= 0 && h.Size() != size {
		_ = s.Delete(ctx, key)
		return Object{}, fmt.Errorf("%w: declared size %d, read %d", ports.ErrInvalid, size, h.Size())
	}
	return Object{Key: key, Size: h.Size(), ContentType: contentType, SHA256: h.SHA256()}, nil
}

// Get implements Store.
func (s *S3) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if err := ValidKey(key); err != nil {
		return nil, Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.cfg.Bucket), Key: aws.String(key)})
	if err != nil {
		if isNotFound(err) {
			return nil, Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
		}
		return nil, Object{}, fmt.Errorf("objstore s3: get %s: %w", key, err)
	}
	return out.Body, Object{Key: key, Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// Head implements Store.
func (s *S3) Head(ctx context.Context, key string) (Object, error) {
	if err := ValidKey(key); err != nil {
		return Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
	}
	out, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(s.cfg.Bucket), Key: aws.String(key)})
	if err != nil {
		if isNotFound(err) {
			return Object{}, fmt.Errorf("%w: object %s", ports.ErrNotFound, key)
		}
		return Object{}, fmt.Errorf("objstore s3: head %s: %w", key, err)
	}
	return Object{Key: key, Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// Delete implements Store. S3 answers 204 for a missing key.
func (s *S3) Delete(ctx context.Context, key string) error {
	if err := ValidKey(key); err != nil {
		return err
	}
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.cfg.Bucket), Key: aws.String(key)})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("objstore s3: delete %s: %w", key, err)
	}
	return nil
}

// List implements Store. The cursor is S3's continuation token.
func (s *S3) List(ctx context.Context, prefix, cursor string) (common.ObjectPage, error) {
	in := &s3.ListObjectsV2Input{
		Bucket:  aws.String(s.cfg.Bucket),
		Prefix:  aws.String(prefix),
		MaxKeys: aws.Int32(int32(s.cfg.PageSize)),
	}
	if cursor != "" {
		in.ContinuationToken = aws.String(cursor)
	}
	out, err := s.client.ListObjectsV2(ctx, in)
	if err != nil {
		return common.ObjectPage{}, fmt.Errorf("objstore s3: list %s: %w", prefix, err)
	}
	page := common.ObjectPage{Items: make([]Object, 0, len(out.Contents))}
	for _, o := range out.Contents {
		page.Items = append(page.Items, Object{Key: aws.ToString(o.Key), Size: aws.ToInt64(o.Size), ContentType: ContentType(aws.ToString(o.Key))})
	}
	if aws.ToBool(out.IsTruncated) {
		page.NextCursor = aws.ToString(out.NextContinuationToken)
	}
	return page, nil
}

// SignedURL implements Store: a presigned GET that works without credentials.
func (s *S3) SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	if err := ValidKey(key); err != nil {
		return "", err
	}
	if ttl <= 0 {
		return "", fmt.Errorf("%w: ttl must be positive", ports.ErrInvalid)
	}
	req, err := s.presign.PresignGetObject(ctx,
		&s3.GetObjectInput{Bucket: aws.String(s.cfg.Bucket), Key: aws.String(key)},
		s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("objstore s3: presign %s: %w", key, err)
	}
	return req.URL, nil
}

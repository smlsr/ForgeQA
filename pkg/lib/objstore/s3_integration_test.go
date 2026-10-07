//go:build integration

package objstore

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

// minioStore opens the compose MinIO (make compose-up). QA_OBJSTORE_ENDPOINT,
// QA_OBJSTORE_ACCESS_KEY and QA_OBJSTORE_SECRET_KEY override the local defaults.
// Every test uses its own prefix inside a scratch bucket, so runs never collide.
func minioStore(t *testing.T) *S3 {
	t.Helper()
	pick := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	s, err := NewS3(bg, S3Config{
		Endpoint:  pick("QA_OBJSTORE_ENDPOINT", "http://localhost:9000"),
		Bucket:    "forge-qa-objstore-it",
		AccessKey: pick("QA_OBJSTORE_ACCESS_KEY", "forgeqa"),
		SecretKey: pick("QA_OBJSTORE_SECRET_KEY", "forgeqa-local-only"),
		PageSize:  2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.client.HeadBucket(bg, &s3.HeadBucketInput{Bucket: aws.String(s.cfg.Bucket)}); err != nil {
		if _, err := s.client.CreateBucket(bg, &s3.CreateBucketInput{Bucket: aws.String(s.cfg.Bucket)}); err != nil {
			t.Fatalf("MinIO is not reachable (start it with make compose-up): %v", err)
		}
	}
	return s
}

func TestObjstore_AC5_S3AgainstMinIO_conformanceAndSignedURL(t *testing.T) {
	s := minioStore(t)
	t.Run("conformance", func(t *testing.T) {
		portstest.ObjectStoreSuite(t, func() ports.ObjectStore { return s })
	})

	const key = "it/signed/junit.xml"
	const size = 2<<20 + 17
	info, err := s.Put(bg, key, &patternReader{left: size}, size, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Delete(bg, key) })
	if info.SHA256 != patternDigest(size) || info.Size != size {
		t.Errorf("Put = %+v", info)
	}
	head, err := s.Head(bg, key)
	if err != nil || head.Size != size || head.ContentType != "application/xml" {
		t.Errorf("Head = %+v, %v", head, err)
	}
	u, err := s.SignedURL(bg, key, SignedURLTTL)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequestWithContext(bg, http.MethodGet, u, http.NoBody)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	h := NewHasher(resp.Body)
	if _, err := io.Copy(io.Discard, h); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || h.Size() != size || h.SHA256() != info.SHA256 {
		t.Errorf("signed download = %d, %d bytes, sha %s", resp.StatusCode, h.Size(), h.SHA256())
	}
	if _, _, err := s.Get(bg, "it/signed/missing"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Get of a missing key = %v", err)
	}
	if err := Check(bg, s); err != nil {
		t.Errorf("readiness canary: %v", err)
	}
	if strings.Contains(u, "forgeqa-local-only") {
		t.Error("the signed URL leaks the secret key")
	}
}

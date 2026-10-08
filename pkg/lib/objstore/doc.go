// Package objstore is the one adapter to the object store that holds evidence:
// junit, videos, traces, WAVs, transcripts, datasets and bundles. None of it is
// stored in Postgres.
//
// Store is ports.ObjectStore. Three implementations satisfy it:
//
//	s3   aws-sdk-go-v2, path-style addressing for MinIO, uploads streamed in
//	     5 MiB parts so memory stays flat whatever the object size
//	gcs  cloud.google.com/go/storage with application default credentials
//	fs   a folder (QA_OBJSTORE_FS_ROOT) with atomic writes; its signed URL is an
//	     HMAC token that qa-api serves at GET /v1/objects/{token}
//
// New picks one from Config (read from QA_OBJSTORE_* by ConfigFromEnv). Keys are
// validated before any store call: no empty, "." or ".." segment, no leading
// slash, no control characters. A missing key is ports.ErrNotFound for Get and
// Head, and a no-op for Delete.
//
// Put hashes the stream while it is written and returns the SHA-256 and the
// byte count in the returned Object, so a caller never re-reads an upload. Get
// and Head leave SHA256 empty: the evidence index (pkg/lib/evidence) keeps the
// digest.
//
// Check is the readiness probe: a put, get and delete of a canary object.
package objstore

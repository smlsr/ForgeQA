package evidence

import (
	"fmt"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/objstore"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Prefix starts every evidence key.
const Prefix = "qa/"

// Key is the object key of run evidence: qa/{tenant}/{project}/{ticket}/pass{N}/{name}.
func Key(tenant, project, ticket string, pass int, name string) string {
	return Prefix + strings.Join([]string{tenant, project, ticket, "pass" + strconv.Itoa(pass), name}, "/")
}

// ManualKey is the object key of evidence a reviewer attached to a manual-queue
// item: the run's key prefix, then manual/{reviewId}/{evidenceId}/{filename}.
func ManualKey(tenant, project, ticket string, pass int, reviewID, evidenceID, filename string) string {
	return Key(tenant, project, ticket, pass, strings.Join([]string{"manual", reviewID, evidenceID, filename}, "/"))
}

// validSegment reports whether s can be one key segment.
func validSegment(what, s string) error {
	if s == "" || strings.Contains(s, "/") || objstore.ValidKey(s) != nil {
		return fmt.Errorf("%w: %s %q is not a valid key segment", ports.ErrInvalid, what, s)
	}
	return nil
}

// validName reports whether name is a file name, optionally in sub-folders.
func validName(what, name string) error {
	if objstore.ValidKey(name) != nil {
		return fmt.Errorf("%w: %s %q is not a valid file name", ports.ErrInvalid, what, name)
	}
	return nil
}

package skills

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	// ErrNotApplicable is returned by Execute before any sandbox starts when the
	// skill is not enabled for the project, or proves none of the run's applicable kinds.
	ErrNotApplicable = errors.New("skills: skill is not applicable to this run")
	// ErrEvidenceMissing is returned when a rule in evidenceRules.required has no file.
	ErrEvidenceMissing = errors.New("skills: required evidence is missing")
	// ErrDigestMismatch is returned when a skill folder no longer matches its catalog digest.
	ErrDigestMismatch = errors.New("skills: skill folder differs from its catalog digest")
	// ErrDuplicateKey is returned when two folders declare the same key.
	ErrDuplicateKey = errors.New("skills: duplicate skill key")
	// ErrInvalidSkill matches every manifest or SKILL.md validation failure.
	ErrInvalidSkill = errors.New("skills: invalid skill")
)

// ProblemError is one validation failure of one skill folder.
type ProblemError struct {
	// Path is the folder (or file) the problem is in.
	Path string
	// Pointer is the JSON pointer into skill.yaml, when the problem is in the manifest.
	Pointer string
	// Section is the missing SKILL.md section, when the problem is in the guide.
	Section string
	// Message says what is wrong.
	Message string
}

// Error names the path, then the pointer or section.
func (e *ProblemError) Error() string {
	switch {
	case e.Pointer != "":
		return fmt.Sprintf("%s: %s: %s", e.Path, e.Pointer, e.Message)
	case e.Section != "":
		return fmt.Sprintf("%s: SKILL.md section %q: %s", e.Path, e.Section, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

// Is makes errors.Is(err, ErrInvalidSkill) true.
func (e *ProblemError) Is(target error) bool { return target == ErrInvalidSkill }

// DuplicateKeyError names the skill key and every folder that declares it.
type DuplicateKeyError struct {
	Key   string
	Paths []string
}

// Error lists both paths.
func (e *DuplicateKeyError) Error() string {
	return fmt.Sprintf("%s: %q declared by %s", ErrDuplicateKey.Error(), e.Key, strings.Join(e.Paths, " and "))
}

// Is makes errors.Is(err, ErrDuplicateKey) true.
func (e *DuplicateKeyError) Is(target error) bool {
	return target == ErrDuplicateKey || target == ErrInvalidSkill
}

// EvidenceMissingError names the rules without a file.
type EvidenceMissingError struct {
	Skill   string
	Missing []string
}

// Error names the skill and each missing rule.
func (e *EvidenceMissingError) Error() string {
	m := append([]string(nil), e.Missing...)
	sort.Strings(m)
	return fmt.Sprintf("%s: skill %s produced no %s", ErrEvidenceMissing.Error(), e.Skill, strings.Join(m, ", "))
}

// Is makes errors.Is(err, ErrEvidenceMissing) true.
func (e *EvidenceMissingError) Is(target error) bool { return target == ErrEvidenceMissing }

// NotApplicableError says why a skill was refused.
type NotApplicableError struct {
	Skill  string
	Reason string
}

// Error names the skill and the reason.
func (e *NotApplicableError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrNotApplicable.Error(), e.Skill, e.Reason)
}

// Is makes errors.Is(err, ErrNotApplicable) true.
func (e *NotApplicableError) Is(target error) bool { return target == ErrNotApplicable }

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ports.ErrInvalid, fmt.Sprintf(format, a...))
}

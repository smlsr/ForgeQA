package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Environment keys read by NewUnpackerFromEnv.
const (
	// EnvUnpackTokenMode selects the Unpacker: stub, module or jwks-url.
	EnvUnpackTokenMode = "QA_UNPACK_TOKEN_MODE"
	// EnvUnpackStubFile is the token table of stub mode.
	EnvUnpackStubFile = "QA_UNPACK_STUB_FILE"
)

// Unpacker modes of QA_UNPACK_TOKEN_MODE.
const (
	ModeStub   = "stub"
	ModeModule = "module"
	ModeJWKS   = "jwks-url"

	// DefaultStubFile is the stub token table when QA_UNPACK_STUB_FILE is unset.
	DefaultStubFile = "fixtures/data/tokens.json"
)

// Unpacker turns a bearer token into claims. It is the one seam to the
// company token module: implementations return ErrMalformed, ErrExpired or
// ErrNoTenant (wrapped or bare) and the middleware maps them to 401.
type Unpacker interface {
	// UnpackToken verifies token and returns its claims.
	UnpackToken(token string) (common.Claims, error)
}

// stubToken is one row of the tokens.json fixture.
type stubToken struct {
	Token       string        `json:"token"`
	TenantID    string        `json:"tenantId"`
	SubTenantID string        `json:"subTenantId"`
	Subject     string        `json:"subject"`
	Roles       []common.Role `json:"roles"`
	ProjectIDs  []string      `json:"projectIds"`
	Exp         int64         `json:"exp"`
	Expired     bool          `json:"expired"`
}

// StubUnpacker answers from a fixed token table, in process, for local runs
// and tests. A token marked "expired": true yields ErrExpired, an unknown token
// ErrMalformed, and a row without a tenant ErrNoTenant.
type StubUnpacker struct {
	tokens map[string]stubToken
}

// NewStubUnpacker reads the token table at path (the format of
// fixtures/data/tokens.json: {"tokens":[{"token","tenantId","subTenantId",
// "subject","roles","projectIds","expired"}]}).
func NewStubUnpacker(path string) (*StubUnpacker, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("auth: stub tokens: %w", err)
	}
	u, err := NewStubUnpackerFromJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("auth: stub tokens %s: %w", path, err)
	}
	return u, nil
}

// NewStubUnpackerFromJSON builds a StubUnpacker from the contents of a token table.
func NewStubUnpackerFromJSON(raw []byte) (*StubUnpacker, error) {
	var file struct {
		Tokens []stubToken `json:"tokens"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, err
	}
	u := &StubUnpacker{tokens: make(map[string]stubToken, len(file.Tokens))}
	for _, t := range file.Tokens {
		if t.Token == "" {
			return nil, errors.New("a token row has no token string")
		}
		u.tokens[t.Token] = t
	}
	return u, nil
}

// UnpackToken looks token up in the table.
func (u *StubUnpacker) UnpackToken(token string) (common.Claims, error) {
	t, ok := u.tokens[token]
	if !ok {
		return common.Claims{}, ErrMalformed
	}
	if t.Expired {
		return common.Claims{}, ErrExpired
	}
	if t.TenantID == "" {
		return common.Claims{}, ErrNoTenant
	}
	return common.Claims{
		TenantID:    t.TenantID,
		SubTenantID: t.SubTenantID,
		Subject:     t.Subject,
		Roles:       append([]common.Role{}, t.Roles...),
		ProjectIDs:  append([]string{}, t.ProjectIDs...),
		Exp:         t.Exp,
	}, nil
}

// ModuleFunc is the UnpackToken function of the provided company module.
type ModuleFunc func(token string) (common.Claims, error)

var (
	moduleMu sync.RWMutex
	module   ModuleFunc
)

// RegisterModule links the company token module into the process. It is called
// from one build-tagged file of the deployment that imports the module; this
// package never imports it, so the build stays free of the company dependency
// until a deployment opts in.
func RegisterModule(fn ModuleFunc) {
	moduleMu.Lock()
	defer moduleMu.Unlock()
	module = fn
}

// ModuleUnpacker wraps the registered company module. An error the module
// returns that is not one of the typed errors becomes ErrMalformed, so a
// module bug can never grant access, and the middleware still answers 401.
type ModuleUnpacker struct {
	fn ModuleFunc
}

// NewModuleUnpacker returns the Unpacker of the registered module, or
// ErrModuleUnavailable when none was registered.
func NewModuleUnpacker() (*ModuleUnpacker, error) {
	moduleMu.RLock()
	defer moduleMu.RUnlock()
	if module == nil {
		return nil, ErrModuleUnavailable
	}
	return &ModuleUnpacker{fn: module}, nil
}

// UnpackToken calls the module and checks that the claims name a tenant.
func (u *ModuleUnpacker) UnpackToken(token string) (common.Claims, error) {
	claims, err := u.fn(token)
	switch {
	case errors.Is(err, ErrExpired), errors.Is(err, ErrNoTenant), errors.Is(err, ErrMalformed):
		return common.Claims{}, err
	case err != nil:
		return common.Claims{}, fmt.Errorf("%w: %v", ErrMalformed, err)
	case claims.TenantID == "":
		return common.Claims{}, ErrNoTenant
	}
	return claims, nil
}

// JWKSUnpacker is the unpacker of mode jwks-url: it will verify tokens against
// a key set served at URL. It is reserved; UnpackToken always fails.
type JWKSUnpacker struct {
	// URL is the key set location.
	URL string
}

// UnpackToken returns ErrJWKSNotImplemented.
func (JWKSUnpacker) UnpackToken(string) (common.Claims, error) {
	return common.Claims{}, ErrJWKSNotImplemented
}

// NewUnpackerFromEnv builds the Unpacker named by QA_UNPACK_TOKEN_MODE (default
// stub). Stub mode reads QA_UNPACK_STUB_FILE (default fixtures/data/tokens.json).
// An unknown mode, an unreadable stub file, or module mode without a linked
// module is an error, so the process fails at startup and never serves
// unauthenticated.
func NewUnpackerFromEnv(getenv func(string) string) (Unpacker, error) {
	mode := getenv(EnvUnpackTokenMode)
	if mode == "" {
		mode = ModeStub
	}
	switch mode {
	case ModeStub:
		path := getenv(EnvUnpackStubFile)
		if path == "" {
			path = DefaultStubFile
		}
		return NewStubUnpacker(path)
	case ModeModule:
		return NewModuleUnpacker()
	case ModeJWKS:
		return nil, ErrJWKSNotImplemented
	default:
		return nil, fmt.Errorf("auth: %s=%q is not one of stub, module, jwks-url", EnvUnpackTokenMode, mode)
	}
}

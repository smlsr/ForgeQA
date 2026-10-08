package auth

import "errors"

// Typed errors an Unpacker returns. Bearer maps each to a 401.
var (
	// ErrMalformed means the token is not a token this deployment issued.
	ErrMalformed = errors.New("auth: malformed token")
	// ErrExpired means the token was valid and its lifetime is over.
	ErrExpired = errors.New("auth: token expired")
	// ErrNoTenant means the token carries no tenant, which no request may lack.
	ErrNoTenant = errors.New("auth: token has no tenant")
	// ErrModuleUnavailable means QA_UNPACK_TOKEN_MODE=module but no company
	// module was linked into this build (see RegisterModule).
	ErrModuleUnavailable = errors.New("auth: unpack token module is not linked into this build")
	// ErrJWKSNotImplemented is returned by the jwks-url unpacker, which is
	// reserved for a later release.
	ErrJWKSNotImplemented = errors.New("auth: jwks-url mode is not implemented yet")
)

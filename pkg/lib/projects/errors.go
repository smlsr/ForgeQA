package projects

import (
	"errors"
	"net/http"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// Codes of the 409 answers this package adds to the httpx set.
const (
	// CodeArchived is the code of a request that needs an active project.
	CodeArchived = "archived"
	// CodeLastAdmin is the code of removing the only project_admin member.
	CodeLastAdmin = "last_admin"
)

// ErrArchived is the 409 {"code":"archived"} answer for a request that needs an
// active project.
func ErrArchived() *httpx.Error {
	return &httpx.Error{Status: http.StatusConflict, Code: CodeArchived, Message: "the project is archived"}
}

// ErrLastAdmin is the 409 {"code":"last_admin"} answer for removing the only
// project_admin of a project.
func ErrLastAdmin() *httpx.Error {
	return &httpx.Error{Status: http.StatusConflict, Code: CodeLastAdmin, Message: "the last project_admin cannot be removed"}
}

func errProjectNotFound() *httpx.Error { return httpx.NotFound("project not found") }

// uniqueViolation reports whether err is a PostgreSQL unique_violation, without
// importing the driver: its error type has an SQLState method.
func uniqueViolation(err error) bool {
	var s interface{ SQLState() string }
	return errors.As(err, &s) && s.SQLState() == "23505"
}

// schemaViolation turns a settings document that breaks the project-config
// schema into a 422; the text names JSON pointers, never values.
func schemaViolation(err error) error {
	var ve *jsonschema.ValidationError
	if errors.As(err, &ve) || errors.Is(err, jsonschema.ErrInvalidJSON) {
		return httpx.Unprocessable("settings do not match the project configuration schema: " + err.Error())
	}
	return err
}

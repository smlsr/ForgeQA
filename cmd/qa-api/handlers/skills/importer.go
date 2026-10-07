package skills

import (
	"errors"
	"io"
	"mime"
	"net/http"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

const (
	uploadField = "file"
	// multipartOverhead is the room a multipart body has beyond the zip it carries.
	multipartOverhead = 1 << 20
	maxGitBodyBytes   = 4 << 10
)

type gitImport struct {
	GitURL string `json:"gitUrl"`
	Ref    string `json:"ref"`
}

type invalidBody struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Errors  []FieldError `json:"errors"`
}

// importSkill answers POST /v1/skills/import. The body is a multipart upload
// with a zip in field "file", or JSON {gitUrl, ref}. The folder is validated;
// a valid one becomes a qa_skills row of origin imported and maturity
// proposed, owned by the caller's project. Enabling it is a separate PATCH.
func (s *Service) importSkill(w http.ResponseWriter, r *http.Request) error {
	projectID, err := s.project(r)
	if err != nil {
		return err
	}
	files, err := s.readSource(w, r)
	if err != nil {
		return err
	}
	files, folder := unwrap(files)
	entry, err := s.Validator.Validate(files)
	var invalid *InvalidError
	if errors.As(err, &invalid) {
		return respond(w, http.StatusUnprocessableEntity, invalidBody{Code: CodeInvalidManifest, Message: "skill folder is not a valid skill", Errors: invalid.Errors})
	}
	if err != nil {
		return err
	}
	if folder != "" && folder != entry.Key {
		return respond(w, http.StatusUnprocessableEntity, invalidBody{
			Code: CodeInvalidManifest, Message: "skill folder is not a valid skill",
			Errors: []FieldError{{Pointer: "/key", Message: "key must equal the folder name " + folder}},
		})
	}
	entry.ProjectID = projectID
	entry.Origin = OriginImported
	if err := s.Store.InsertCatalog(r.Context(), entry); err != nil {
		if errors.Is(err, ErrDuplicate) {
			return respond(w, http.StatusConflict, conflictBody{Code: CodeDuplicate, Message: "skill " + entry.Key + " " + entry.Version + " already exists"})
		}
		return err
	}
	if err := s.publish(r, projectID, entry.Key, ActionImport, entry.Version); err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusCreated, entry)
}

// readSource returns the files of the uploaded zip or the cloned repository.
func (s *Service) readSource(w http.ResponseWriter, r *http.Request) (map[string][]byte, error) {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch mt {
	case "multipart/form-data":
		r.Body = http.MaxBytesReader(w, r.Body, MaxImportBytes+multipartOverhead)
		if err := r.ParseMultipartForm(MaxImportBytes); err != nil {
			return nil, tooLargeOr(err, "multipart body could not be read")
		}
		defer func() { _ = r.MultipartForm.RemoveAll() }()
		f, _, err := r.FormFile(uploadField)
		if err != nil {
			return nil, httpx.BadRequest("multipart field " + uploadField + " with the zip is required")
		}
		defer func() { _ = f.Close() }()
		data, err := io.ReadAll(io.LimitReader(f, MaxImportBytes+1))
		if err != nil {
			return nil, httpx.BadRequest("zip could not be read")
		}
		if len(data) > MaxImportBytes {
			return nil, httpx.E(httpx.CodePayloadTooLarge, "skill zip is larger than 20 MiB")
		}
		files, err := readZip(data, MaxImportBytes)
		return files, archiveErr(err)
	case "application/json":
		var req gitImport
		if err := httpx.DecodeJSON(r, &req, maxGitBodyBytes, httpx.Strict()); err != nil {
			return nil, err
		}
		if req.GitURL == "" {
			return nil, httpx.BadRequest("gitUrl is required")
		}
		if s.Fetcher == nil {
			return nil, &httpx.Error{Status: http.StatusNotImplemented, Code: CodeNotConfigured, Message: "git import is not configured"}
		}
		files, err := s.Fetcher.Fetch(r.Context(), req.GitURL, req.Ref)
		switch {
		case errors.Is(err, ports.ErrInvalid):
			return nil, httpx.BadRequest("gitUrl must be an https or ssh URL and ref a branch or tag name")
		case errors.Is(err, ErrFetch):
			return nil, &httpx.Error{Status: http.StatusBadGateway, Code: CodeFetchFailed, Message: "git source could not be fetched"}
		}
		return files, archiveErr(err)
	default:
		return nil, httpx.BadRequest("send multipart/form-data with a zip in field file, or JSON {gitUrl, ref}")
	}
}

func archiveErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errTooLarge):
		return httpx.E(httpx.CodePayloadTooLarge, "skill folder is larger than 20 MiB")
	case errors.Is(err, errArchive):
		return httpx.BadRequest("upload is not a readable zip")
	default:
		return err
	}
}

func tooLargeOr(err error, msg string) error {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return httpx.E(httpx.CodePayloadTooLarge, "skill zip is larger than 20 MiB")
	}
	return httpx.BadRequest(msg)
}

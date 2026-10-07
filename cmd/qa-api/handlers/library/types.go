package library

import (
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	lib "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/library"
)

// Provenance says where an asset came from. The list carries the summary; the
// detail adds the fingerprint.
type Provenance struct {
	RunID       string   `json:"runId,omitempty"`
	TicketRef   string   `json:"ticketRef,omitempty"`
	StepsRev    int      `json:"stepsRev,omitempty"`
	ACIDs       []string `json:"acIds"`
	Fingerprint string   `json:"fingerprint,omitempty"`
}

// Item is one library asset as the list, search and approve routes return it.
type Item struct {
	ID            string               `json:"id"`
	SkillKey      string               `json:"skillKey"`
	Kind          common.AssetKind     `json:"kind,omitempty"`
	Path          string               `json:"path"`
	Name          string               `json:"name"`
	Approval      common.AssetApproval `json:"approval"`
	Reusable      bool                 `json:"reusable"`
	Stats         common.AssetStats    `json:"stats"`
	Provenance    Provenance           `json:"provenance"`
	LatestVersion int                  `json:"latestVersion"`
	Origin        common.AssetOrigin   `json:"origin,omitempty"`
}

// Detail is GET /v1/library/{id}: the item, the full provenance and the versions.
type Detail struct {
	Item
	Versions []VersionItem `json:"versions"`
}

// SearchItem is one ranked result of POST /v1/library/search.
type SearchItem struct {
	Item
	// Score is the similarity in [0,1].
	Score float64 `json:"score"`
	// MatchedOn names the request inputs the asset satisfied: acText, area, skill.
	MatchedOn []string `json:"matchedOn"`
	// Method is embedding or trigram: how the score was computed.
	Method string `json:"method"`
}

// VersionItem is one row of qa_test_asset_versions.
type VersionItem struct {
	ID          string    `json:"id"`
	Version     int       `json:"version"`
	Fingerprint string    `json:"fingerprint"`
	Supersedes  string    `json:"supersedes,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

func itemOf(a common.TestAsset, version int) Item {
	it := Item{
		ID: a.ID, SkillKey: a.SkillKey, Kind: a.Kind, Path: a.Path, Name: a.Name,
		Approval: a.Approval, Reusable: a.Reusable && !a.Retired, Origin: a.Origin,
		LatestVersion: version, Provenance: Provenance{ACIDs: []string{}},
	}
	if a.Stats != nil {
		it.Stats = *a.Stats
	}
	if p := a.Provenance; p != nil {
		it.Provenance = Provenance{RunID: p.RunID, TicketRef: p.TicketRef, StepsRev: p.StepsRev, ACIDs: append([]string{}, p.ACIDs...)}
	}
	return it
}

func detailOf(rec lib.Record, vs []lib.Version) Detail {
	d := Detail{Item: itemOf(rec.Asset, rec.Version), Versions: versionItems(vs)}
	d.Provenance.Fingerprint = rec.Asset.Fingerprint
	return d
}

func versionItems(vs []lib.Version) []VersionItem {
	out := make([]VersionItem, 0, len(vs))
	for _, v := range vs {
		out = append(out, VersionItem{ID: v.ID, Version: v.Version, Fingerprint: v.Fingerprint, Supersedes: v.Supersedes, CreatedAt: v.CreatedAt})
	}
	return out
}

// withAC keeps the matches whose provenance proves the acceptance criterion ac.
func withAC(ms []lib.Match, ac string) []lib.Match {
	out := make([]lib.Match, 0, len(ms))
	for _, m := range ms {
		if p := m.Asset.Provenance; p != nil && slices.Contains(p.ACIDs, ac) {
			out = append(out, m)
		}
	}
	return out
}

// matchedOn reports which inputs of a search the match satisfied. Every
// returned asset passed the area and skill filters; acText counts when the
// criterion text overlapped the asset at all.
func matchedOn(m lib.Match, byArea, bySkill bool) []string {
	out := []string{}
	if m.Score > 0 {
		out = append(out, "acText")
	}
	if byArea {
		out = append(out, "area")
	}
	if bySkill {
		out = append(out, "skill")
	}
	return out
}

func cleanAreas(in []string) []string {
	var out []string
	for _, a := range in {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

const cursorPrefix = "o"

// decodeCursor reads the offset a previous page encoded. The cursor is opaque
// to clients; an empty cursor is the first page.
func decodeCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !strings.HasPrefix(string(raw), cursorPrefix+":") {
		return 0, httpx.BadRequest("cursor is not valid")
	}
	n, err := strconv.Atoi(strings.TrimPrefix(string(raw), cursorPrefix+":"))
	if err != nil || n < 0 {
		return 0, httpx.BadRequest("cursor is not valid")
	}
	return n, nil
}

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(cursorPrefix + ":" + strconv.Itoa(offset)))
}

// window returns the page of ms that starts at offset and the cursor of the
// next page, or "" on the last one.
func window(ms []lib.Match, offset, limit int) ([]lib.Match, string) {
	if offset >= len(ms) {
		return nil, ""
	}
	end := min(offset+limit, len(ms))
	next := ""
	if end < len(ms) {
		next = encodeCursor(end)
	}
	return ms[offset:end], next
}

package handler

import (
	"encoding/json"
	"net/http"

	"onprem_release/internal/anonymize"
	"onprem_release/internal/httpx"
	"onprem_release/internal/model"
)

// TASK R5 — create a public release (admin only).
//
// POST /api/v1/release        body (optional): {"k": 5, "l": 2}
//
//  1. Read k and l from the body; when missing, use the policy values (h.Policy.Release).
//     Tip: decode into  struct{ K *int `json:"k"`; L *int `json:"l"` }  — a nil pointer means "not sent".
//     k must be 2..100 and l must be 1..k, otherwise answer 400.
//     (An empty body is fine: httpx.DecodeJSON returns io.EOF then.)
//  2. Load all participants (h.Store.AllParticipants) and call anonymize.Anonymize
//     with h.Policy.Release, k and l.
//  3. If nothing is left, or the suppressed percentage is above policy
//     release.max_suppression_pct, answer 422 with {"error": "...", "report": <report>}
//     and save nothing: the generalization in policy.json must be adjusted.
//  4. Otherwise save the release (h.Store.SaveRelease: the report and the released
//     rows as JSON text with encoding/json, created by the username in the request
//     context, see model.UserFromContext) and answer 201 {"release_id": ..., "report": <report>}.
//
// Server errors: httpx.ServerError. See docs/API_CONTRACT.md.
func (h *Handler) CreateRelease(w http.ResponseWriter, r *http.Request) {
	var body struct {
		K *int `json:"k"`
		L *int `json:"l"`
	}
	if err := httpx.DecodeJSON(w, r, &body); err != nil && err.Error() != "EOF" {
		httpx.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}
	k, l := h.Policy.Release.K, h.Policy.Release.L
	if body.K != nil {
		k = *body.K
	}
	if body.L != nil {
		l = *body.L
	}
	if k < 2 || k > 100 || l < 1 || l > k {
		httpx.Error(w, http.StatusBadRequest, "k must be 2..100 and l must be 1..k")
		return
	}
	rows, err := h.Store.AllParticipants(r.Context())
	if err != nil {
		httpx.ServerError(w, err)
		return
	}
	released, report := anonymize.Anonymize(rows, h.Policy.Release, k, l)
	if len(released) == 0 || report.SuppressedPct > h.Policy.Release.MaxSuppressionPct {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "release does not meet publication thresholds", "report": report})
		return
	}
	user, _ := model.UserFromContext(r.Context())
	repJSON, err := json.Marshal(report)
	if err != nil {
		httpx.ServerError(w, err)
		return
	}
	dataJSON, err := json.Marshal(released)
	if err != nil {
		httpx.ServerError(w, err)
		return
	}
	id, err := h.Store.SaveRelease(r.Context(), user.Username, string(repJSON), string(dataJSON))
	if err != nil {
		httpx.ServerError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"release_id": id, "report": report})
}

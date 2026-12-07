package platform

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------- ids and hashing ----------

func newID(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic("platform: crypto/rand failed: " + err.Error())
	}
	return prefix + hex.EncodeToString(b)
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("platform: crypto/rand failed: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

var idRe = regexp.MustCompile(`^[a-z]{1,4}_[0-9a-f]{24}$`)

func validID(id string) bool { return idRe.MatchString(id) }

// validOrgID is validID plus the one organisation whose id is fixed rather
// than generated: the Karma desk ("org_karma_desk", karma_desk.go). Every
// check that guards an organisation id used in a file path must use this, or
// the desk org is refused ("storage error", or a dropped audit line) while
// every generated org passes.
func validOrgID(id string) bool { return id == karmaDeskOrgID || validID(id) }

// ---------- JSON responses ----------

type apiError struct {
	Status int
	Code   string
	Msg    string
	Extra  map[string]any
	cause  error // server-side only; never written to the client
}

func (e *apiError) Error() string { return e.Code + ": " + e.Msg }

func (e *apiError) withCause(err error) *apiError {
	if e != nil {
		e.cause = err
	}
	return e
}

func errf(status int, code, format string, a ...any) *apiError {
	return &apiError{Status: status, Code: code, Msg: fmt.Sprintf(format, a...)}
}

// storageErr is the catch-all 500 the client sees as {"code":"storage","error":"storage error"}.
// The underlying error is kept for the server log and is not added to the body.
func storageErr(err error) *apiError {
	return errf(http.StatusInternalServerError, "storage", "storage error").withCause(err)
}

// logHiddenCause writes the real error behind a generic 500, if one was attached.
// It logs the method, path (no query), org id when known, the error and its
// unwrap chain. It does not log request bodies, file contents or secrets.
func logHiddenCause(r *http.Request, a *authCtx, e *apiError) {
	if e == nil || e.cause == nil {
		return
	}
	method, path, org := "-", "-", "-"
	if r != nil {
		method = r.Method
		path = r.URL.Path
	}
	if a != nil && a.Org.ID != "" {
		org = a.Org.ID
	}
	log.Printf("platform: %s on %s %s org %s: %v; cause chain: %s", e.Code, method, path, org, e.cause, errorChain(e.cause))
}

func errorChain(err error) string {
	var parts []string
	seen := map[error]struct{}{}
	for err != nil {
		if _, ok := seen[err]; ok {
			break
		}
		seen[err] = struct{}{}
		parts = append(parts, err.Error())
		err = errors.Unwrap(err)
	}
	return strings.Join(parts, " -> ")
}

var errNotFoundAPI = &apiError{Status: http.StatusNotFound, Code: "not_found", Msg: "not found"}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, e *apiError) {
	body := map[string]any{"error": e.Msg, "code": e.Code}
	for k, v := range e.Extra {
		body[k] = v
	}
	writeJSON(w, e.Status, body)
}

const maxJSONBody = 1 << 20

// decodeJSON reads a bounded JSON body. It requires a JSON content type
// (defence in depth against cross-site form posts) and rejects trailing data.
func decodeJSON(r *http.Request, v any) *apiError {
	ct := r.Header.Get("Content-Type")
	mt, _, err := mime.ParseMediaType(ct)
	if err != nil || mt != "application/json" {
		return errf(http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type must be application/json")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBody+1))
	if err != nil {
		return errf(http.StatusBadRequest, "bad_request", "could not read body")
	}
	if len(body) > maxJSONBody {
		return errf(http.StatusRequestEntityTooLarge, "too_large", "body exceeds %d bytes", maxJSONBody)
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	if err := dec.Decode(v); err != nil {
		return errf(http.StatusBadRequest, "invalid_json", "invalid JSON body: %v", err)
	}
	if dec.More() {
		return errf(http.StatusBadRequest, "invalid_json", "trailing data after JSON body")
	}
	return nil
}

// ---------- exact money (paise) ----------

var moneyRe = regexp.MustCompile(`^-?[0-9]{1,13}(\.[0-9]{1,2})?$`)

// parseMoney parses an exact decimal rupee string into paise.
func parseMoney(s string) (int64, error) {
	if !moneyRe.MatchString(s) {
		return 0, errors.New("not an exact decimal with at most 2 decimal places")
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	v := w*100 + f
	if neg {
		v = -v
	}
	return v, nil
}

func fmtMoney(p int64) string {
	neg := p < 0
	if neg {
		p = -p
	}
	s := fmt.Sprintf("%d.%02d", p/100, p%100)
	if neg {
		return "-" + s
	}
	return s
}

// roundDiv divides a by b (b>0) rounding half away from zero.
func roundDiv(a, b int64) int64 {
	if a >= 0 {
		return (a + b/2) / b
	}
	return -((-a + b/2) / b)
}

// ---------- periods ----------

var periodRe = regexp.MustCompile(`^(19|20)[0-9]{2}-(0[1-9]|1[0-2])$`)
var dateRe = regexp.MustCompile(`^(19|20)[0-9]{2}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)

func validPeriod(p string) bool { return periodRe.MatchString(p) }

func validDate(d string) bool {
	if !dateRe.MatchString(d) {
		return false
	}
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func periodStart(p string) time.Time {
	t, _ := time.Parse("2006-01", p)
	return t
}

func daysInPeriod(p string) int {
	t := periodStart(p)
	return t.AddDate(0, 1, -1).Day()
}

// periodsBetween returns the inclusive list of months from..to.
func periodsBetween(from, to string) []string {
	var out []string
	t, end := periodStart(from), periodStart(to)
	for !t.After(end) && len(out) < 1000 {
		out = append(out, t.Format("2006-01"))
		t = t.AddDate(0, 1, 0)
	}
	return out
}

// ---------- tiers ----------

var tierRank = map[string]int{"free": 0, "basic": 1, "premium": 2, "platinum": 3}

func validTier(t string) bool { _, ok := tierRank[t]; return ok }

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

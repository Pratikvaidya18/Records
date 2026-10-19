// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strconv"
)

// Offset pagination for the workstream H list endpoints. The FileStore holds
// whole lists in memory; the PostgreSQL adapter (phase 3) turns limit/offset
// into keyset queries without changing the response shape.
const (
	hPageDefault = 200
	hPageMax     = 500
)

// hPageParams reads ?limit= and ?offset= with strict bounds.
func hPageParams(r *http.Request) (limit, offset int, e *apiError) {
	limit, offset = hPageDefault, 0
	q := r.URL.Query()
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > hPageMax {
			return 0, 0, errf(http.StatusBadRequest, "invalid_limit", "limit must be 1–%d", hPageMax)
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, errf(http.StatusBadRequest, "invalid_offset", "offset must be a non-negative number")
		}
		offset = n
	}
	return limit, offset, nil
}

// hPage slices one page and reports the next offset (-1 when there is none).
func hPage[T any](items []T, limit, offset int) ([]T, int) {
	if offset >= len(items) {
		return []T{}, -1
	}
	end := offset + limit
	next := end
	if end >= len(items) {
		end, next = len(items), -1
	}
	return items[offset:end], next
}

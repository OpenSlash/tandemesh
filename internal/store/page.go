package store

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

// Page asks for one page of a newest-first list. Cursor is the NextCursor
// of the previous page; empty starts at the newest row.
type Page struct {
	Limit  int
	Cursor string
}

// ErrBadCursor is returned for a cursor this store did not issue.
var ErrBadCursor = errors.New("invalid cursor")

// cursor is the sort key and id of the last row of a page. Lists sort by a
// millisecond column then id, so rows sharing a timestamp are neither
// skipped nor repeated across pages.
type cursor struct {
	at int64
	id string
}

func encodeCursor(at int64, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(at, 10) + ":" + id))
}

func decodeCursor(s string) (*cursor, error) {
	if s == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrBadCursor
	}
	at, id, ok := strings.Cut(string(raw), ":")
	if !ok || id == "" {
		return nil, ErrBadCursor
	}
	n, err := strconv.ParseInt(at, 10, 64)
	if err != nil {
		return nil, ErrBadCursor
	}
	return &cursor{at: n, id: id}, nil
}

// keyset narrows a newest-first query to rows after the page's cursor and
// returns the ORDER BY and LIMIT to append. It asks for one row more than
// the limit, so paged can tell whether another page follows.
func (p Page) keyset(col, idCol string, def, max int, where *[]string, args *[]any) (string, int, error) {
	limit := p.Limit
	if limit <= 0 {
		limit = def
	}
	if limit > max {
		limit = max
	}
	c, err := decodeCursor(p.Cursor)
	if err != nil {
		return "", 0, err
	}
	if c != nil {
		*where = append(*where, "("+col+" < ? OR ("+col+" = ? AND "+idCol+" < ?))")
		*args = append(*args, c.at, c.at, c.id)
	}
	*args = append(*args, limit+1)
	return " ORDER BY " + col + " DESC, " + idCol + " DESC LIMIT ?", limit, nil
}

// paged trims the extra row keyset asked for and returns the cursor of
// the next page, or "" on the last one.
func paged[T any](rows []T, limit int, key func(T) (int64, string)) ([]T, string) {
	if len(rows) <= limit {
		return rows, ""
	}
	rows = rows[:limit]
	at, id := key(rows[limit-1])
	return rows, encodeCursor(at, id)
}

// inClause returns "col IN (?,?,…)" for values, or a false condition when
// there are none, so an empty scope matches nothing rather than everything.
func inClause(col string, values []string, args *[]any) string {
	if len(values) == 0 {
		return "1 = 0"
	}
	for _, v := range values {
		*args = append(*args, v)
	}
	return col + " IN (?" + strings.Repeat(",?", len(values)-1) + ")"
}

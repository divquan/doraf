package httpx

import (
	"net/http"
	"regexp"
	"strconv"
)

// Page is one page of a list, as the web apps read it.
type Page struct {
	TotalItems  int64 `json:"totalItems"`
	TotalPages  int64 `json:"totalPages"`
	CurrentPage int64 `json:"currentPage"`
	Limit       int64 `json:"limit"`
	HasNextPage bool  `json:"hasNextPage"`
}

// PageOf reads which page the request wants. A page that does not exist
// becomes the nearest one that does.
func PageOf(r *http.Request, total int64) Page {
	size := min(max(1, queryNumber(r, "limit", 10)), 50)
	pages := (total + size - 1) / size
	page := max(1, min(queryNumber(r, "page", 1), pages))
	return Page{total, pages, page, size, page < pages}
}

// Skip is how many items come before this page.
func (p Page) Skip() int64 { return (p.CurrentPage - 1) * p.Limit }

var digits = regexp.MustCompile(`^\d+$`)

// queryNumber ignores anything that is not a number.
func queryNumber(r *http.Request, name string, fallback int64) int64 {
	value := r.URL.Query().Get(name)
	if !digits.MatchString(value) {
		return fallback
	}
	number, _ := strconv.ParseInt(value, 10, 64) // The largest one if it is too big.
	return number
}

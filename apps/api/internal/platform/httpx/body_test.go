package httpx

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

type sample struct {
	name, role string
	count      int64
	starts     time.Time
	note       *string
}

func readSample(f *Fields) sample {
	return sample{
		f.Text("name", NotBlank(), Length(2, 5)), f.OneOf("role", "A", "B"), f.Whole("count"),
		f.Time("starts"), f.OptionalText("note", MaxLength(3)),
	}
}

func read(body string) (sample, error) {
	return Body(httptest.NewRequest("POST", "/", strings.NewReader(body)), readSample)
}

func TestBodyReportsEveryProblem(t *testing.T) {
	const good = `"name":"Amaé","role":"A","count":3,"starts":"2026-01-02T03:04:05.678+01:00"`
	cases := map[string][]string{
		`{` + good + `}`:                    nil,
		`{` + good + `,"note":null}`:        nil,
		`{` + good + `,"x":1,"owner":true}`: {"property owner should not exist", "property x should not exist"},
		`{` + good + `,"note":"long"}`:      {"note must be shorter than or equal to 3 characters"},
		`{` + good + `,"note":5}`: {
			"note must be shorter than or equal to 3 characters", "note must be a string"},
		``: {
			"name must not be blank", "name must be longer than or equal to 2 characters", "name must be a string",
			"role must be one of the following values: A, B",
			"count must not be greater than 9007199254740991", "count must not be less than 0",
			"count must be an integer number", "starts must be a valid ISO 8601 date string"},
		`{"name":"A\u0000B","role":"C","count":1.5,"starts":"tomorrow"}`: {
			"name must not be blank", "name must be longer than or equal to 2 characters", "name must be a string",
			"role must be one of the following values: A, B", "count must be an integer number",
			"starts must be a valid ISO 8601 date string"},
	}
	for body, want := range cases {
		_, err := read(body)
		var got []string
		if known, ok := errors.AsType[*Error](err); ok {
			got, _ = known.Message.([]string)
		}
		if !reflect.DeepEqual(got, want) || (err == nil) != (want == nil) {
			t.Errorf("%s\n got %q\nwant %q (%v)", body, got, want, err)
		}
	}
}

func TestBodyValues(t *testing.T) {
	got, err := read(`{"name":"Ama","role":"B","count":9007199254740991,"starts":"2026-01-02","note":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if got.count != maxSafe || got.note == nil || *got.note != "" ||
		!got.starts.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("%+v", got)
	}
	if got, _ := read(`{"name":"Ama","role":"B","count":1,"starts":"2026-01-02"}`); got.note != nil {
		t.Error("a missing field looks as if it was cleared")
	}
}

func TestUnreadableBody(t *testing.T) {
	for _, body := range []string{`{`, `[]`, `"text"`, `{} {}`, `{"name":"a","name":"b"}`, `{"name":"` + "\xff" + `"}`} {
		_, err := read(body)
		if known, ok := errors.AsType[*Error](err); !ok || known.Status != 400 {
			t.Errorf("%s: %v", body, err)
		}
	}
	router := NewRouter(discard, nil, "")
	router.Handle("POST /", func(_ http.ResponseWriter, r *http.Request) error {
		_, err := Body(r, readSample)
		return err
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat(" ", maxBody+1))))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a large body got %d", response.Code)
	}
}

func TestList(t *testing.T) {
	read := func(body string) ([]string, error) {
		return Body(httptest.NewRequest("POST", "/", strings.NewReader(body)), func(f *Fields) []string {
			return List(f, "rows", 2, func(f *Fields) string { return f.Text("name") })
		})
	}
	if got, err := read(`{"rows":[{"name":"a"},{"name":"b"}]}`); err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("got %q, %v", got, err)
	}
	for body, want := range map[string][]string{
		`{}`:                               {"rows must contain at least 1 elements", "rows must be an array"},
		`{"rows":[]}`:                      {"rows must contain at least 1 elements"},
		`{"rows":[{},{},{}]}`:              {"rows must contain no more than 2 elements"},
		`{"rows":[{"name":"a"},{"no":1}]}`: {"rows.1.property no should not exist", "rows.1.name must be a string"},
		`{"rows":[null]}`:                  {"rows.each value in nested property rows must be either object or array"},
	} {
		_, err := read(body)
		if known, ok := errors.AsType[*Error](err); !ok || !reflect.DeepEqual(known.Message, want) {
			t.Errorf("%s: %v", body, err)
		}
	}
}

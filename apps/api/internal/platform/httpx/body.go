package httpx

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// maxBody is enough for every route that has no limit of its own.
const maxBody = 64 << 10

// Fields reads a JSON object field by field and collects every problem, so the
// caller can fix them all at once. Fields nobody asked for are refused.
type Fields struct {
	values   map[string]jsontext.Value
	problems []string
}

// ErrNotJSON refuses a body that is not a JSON object.
var ErrNotJSON = BadRequest("The request body is not a valid JSON object")

// RawBody reads a request body as it was sent.
func RawBody(r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(r.Body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return nil, &Error{Status: http.StatusRequestEntityTooLarge, Message: "The request body is too large"}
	} else if err != nil {
		return nil, ErrNotJSON
	}
	return raw, nil
}

// Body reads a request body. An empty one counts as an empty object.
func Body[T any](r *http.Request, read func(*Fields) T) (T, error) {
	var none T
	fields := Fields{values: map[string]jsontext.Value{}}
	raw, err := RawBody(r)
	if err != nil {
		return none, err
	}
	if len(bytes.TrimSpace(raw)) > 0 && json.Unmarshal(raw, &fields.values) != nil {
		return none, ErrNotJSON
	}

	body := read(&fields)
	if problems := fields.finish(); len(problems) > 0 {
		return none, &Error{Status: http.StatusBadRequest, Message: problems}
	}
	return body, nil
}

// finish returns every problem, fields nobody asked for first.
func (f *Fields) finish() []string {
	var unknown []string
	for name := range f.values {
		unknown = append(unknown, "property "+name+" should not exist")
	}
	slices.Sort(unknown)
	return append(unknown, f.problems...)
}

func (f *Fields) take(name string) jsontext.Value {
	value := f.values[name]
	delete(f.values, name)
	return value
}

func (f *Fields) fail(name, problem string) {
	if problem[0] < 'A' || problem[0] > 'Z' {
		problem = name + " " + problem
	}
	f.problems = append(f.problems, problem)
}

// Rule returns what is wrong with a value, or "". The field's name goes before
// it, unless it starts with a capital letter and so names the field itself.
// isText is false when the field is missing or is not text at all.
type Rule func(value string, isText bool) string

func MinLength(least int) Rule {
	return func(value string, isText bool) string {
		if isText && utf8.RuneCountInString(value) >= least {
			return ""
		}
		return fmt.Sprintf("must be longer than or equal to %d characters", least)
	}
}

func MaxLength(most int) Rule {
	return func(value string, isText bool) string {
		if isText && utf8.RuneCountInString(value) <= most {
			return ""
		}
		return fmt.Sprintf("must be shorter than or equal to %d characters", most)
	}
}

// Length reports one problem at a time, unlike MinLength with MaxLength.
func Length(least, most int) Rule {
	return func(value string, isText bool) string {
		if problem := MinLength(least)(value, isText); problem != "" {
			return problem
		}
		return MaxLength(most)(value, isText)
	}
}

func Matches(pattern *regexp.Regexp) Rule {
	return Check("must match /"+pattern.String()+"/ regular expression", pattern.MatchString)
}

func NotBlank() Rule {
	return Check("must not be blank", func(value string) bool { return strings.TrimSpace(value) != "" })
}

func Check(problem string, ok func(string) bool) Rule {
	return func(value string, isText bool) string {
		if isText && ok(value) {
			return ""
		}
		return problem
	}
}

// Text reads required text.
func (f *Fields) Text(name string, rules ...Rule) string {
	return f.text(name, f.take(name), rules)
}

func (f *Fields) text(name string, raw jsontext.Value, rules []Rule) string {
	value, isText := f.formatted(name, raw, rules)
	if !isText {
		f.fail(name, "must be a string")
	}
	return value
}

// Formatted reads required text whose rules already say what it must look like.
func (f *Fields) Formatted(name string, rules ...Rule) string {
	value, _ := f.formatted(name, f.take(name), rules)
	return value
}

func (f *Fields) formatted(name string, raw jsontext.Value, rules []Rule) (value string, isText bool) {
	isText = raw.Kind() == '"' && json.Unmarshal(raw, &value) == nil &&
		!strings.Contains(value, "\x00") // PostgreSQL cannot store it.
	for _, rule := range rules {
		if problem := rule(value, isText); problem != "" {
			f.fail(name, problem)
		}
	}
	return value, isText
}

// OptionalText returns nil when the field is missing. Null and "" both mean
// "clear it", and skip the rules.
func (f *Fields) OptionalText(name string, rules ...Rule) *string {
	raw := f.take(name)
	if raw == nil {
		return nil
	}
	value := ""
	if raw.Kind() != 'n' && string(raw) != `""` {
		value = f.text(name, raw, rules)
	}
	return &value
}

func (f *Fields) OneOf(name string, choices ...string) string {
	raw := f.take(name)
	var value string
	if raw.Kind() != '"' || json.Unmarshal(raw, &value) != nil || !slices.Contains(choices, value) {
		f.fail(name, "must be one of the following values: "+strings.Join(choices, ", "))
	}
	return value
}

func (f *Fields) ID(name string) string {
	raw := f.take(name)
	var value string
	if raw.Kind() != '"' || json.Unmarshal(raw, &value) != nil || !uuid.MatchString(value) {
		f.fail(name, "must be a UUID")
	}
	return strings.ToLower(value)
}

// IDs reads one to most IDs.
func (f *Fields) IDs(name string, most int) []string {
	return f.ids(name, f.take(name), most)
}

// OptionalIDs returns nil when the field is missing or null.
func (f *Fields) OptionalIDs(name string, most int) []string {
	raw := f.take(name)
	if raw == nil || raw.Kind() == 'n' {
		return nil
	}
	return f.ids(name, raw, most)
}

func (f *Fields) ids(name string, raw jsontext.Value, most int) []string {
	var ids []string
	if raw.Kind() != '[' || json.Unmarshal(raw, &ids) != nil || slices.ContainsFunc(ids, func(id string) bool {
		return !uuid.MatchString(id)
	}) {
		f.fail(name, "must be a list of UUIDs")
		return nil
	}
	if len(ids) < 1 || len(ids) > most {
		f.fail(name, fmt.Sprintf("must contain 1 to %d elements", most))
		return nil
	}
	for index, id := range ids {
		ids[index] = strings.ToLower(id)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// maxSafe is the largest whole number the web apps can hold exactly.
const maxSafe = 1<<53 - 1

// Whole reads a whole number that is zero or more, such as money in pesewas.
func (f *Fields) Whole(name string) int64 {
	return f.WholeBetween(name, 0, maxSafe)
}

// WholeBetween reads a whole number within limits.
func (f *Fields) WholeBetween(name string, least, most int64) int64 {
	return f.whole(name, f.take(name), least, most)
}

// OptionalWhole returns nil when the field is missing or null.
func (f *Fields) OptionalWhole(name string) *int64 {
	raw := f.take(name)
	if raw == nil || raw.Kind() == 'n' {
		return nil
	}
	value := f.whole(name, raw, 0, maxSafe)
	return &value
}

func (f *Fields) whole(name string, raw jsontext.Value, least, most int64) int64 {
	var number float64
	isNumber := raw.Kind() == '0' && json.Unmarshal(raw, &number) == nil
	if !isNumber || number > float64(most) {
		f.fail(name, fmt.Sprintf("must not be greater than %d", most))
	}
	if !isNumber || number < float64(least) {
		f.fail(name, fmt.Sprintf("must not be less than %d", least))
	}
	if !isNumber || number != math.Trunc(number) {
		f.fail(name, "must be an integer number")
	}
	return int64(number)
}

// Time reads an ISO 8601 date, or a date and time with its UTC offset.
func (f *Fields) Time(name string) time.Time {
	raw := f.take(name)
	var value string
	if raw.Kind() == '"' && json.Unmarshal(raw, &value) == nil {
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00", time.DateOnly} {
			if parsed, err := time.Parse(layout, value); err == nil && parsed.Year() > 0 {
				return parsed
			}
		}
	}
	f.fail(name, "must be a valid ISO 8601 date string")
	return time.Time{}
}

// List reads one to most objects, each the way read does.
func List[T any](f *Fields, name string, most int, read func(*Fields) T) []T {
	notObjects := "each value in nested property " + name + " must be either object or array"
	raw := f.take(name)
	if raw.Kind() != '[' {
		f.fail(name, "must contain at least 1 elements")
		f.fail(name, "must be an array")
		if raw != nil {
			f.problems = append(f.problems, notObjects)
		}
		return nil
	}

	// Reads one item at a time, so that a list far too long costs little. The
	// JSON is known to be valid by now.
	before := len(f.problems)
	items := jsontext.NewDecoder(bytes.NewBuffer(raw))
	_, _ = items.ReadToken()
	var list []T
	for items.PeekKind() != ']' {
		if len(list) == most {
			f.problems = f.problems[:before]
			f.fail(name, fmt.Sprintf("must contain no more than %d elements", most))
			return nil
		}
		item, err := items.ReadValue()
		fields := Fields{values: map[string]jsontext.Value{}}
		if err != nil || item.Kind() != '{' || json.Unmarshal(item, &fields.values) != nil {
			f.problems = append(f.problems, name+"."+notObjects)
			if err != nil {
				return nil
			}
			list = append(list, *new(T)) // Keeps the count right.
			continue
		}
		value := read(&fields)
		for _, problem := range fields.finish() {
			f.problems = append(f.problems, fmt.Sprintf("%s.%d.%s", name, len(list), problem))
		}
		list = append(list, value)
	}
	if len(list) == 0 {
		f.fail(name, "must contain at least 1 elements")
	}
	return list
}

// Object returns an object as it was sent, for a library to read.
func (f *Fields) Object(name string) jsontext.Value {
	raw := f.take(name)
	if raw.Kind() != '{' {
		f.fail(name, "must be an object")
	}
	return raw
}

var uuid = regexp.MustCompile(`^(?i:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12})$`)

// PathID reads a UUID from the route's path.
func PathID(r *http.Request, name string) (string, error) {
	value := r.PathValue(name)
	if !uuid.MatchString(value) {
		return "", BadRequest("Validation failed (uuid v 4 is expected)")
	}
	return strings.ToLower(value), nil
}

var idempotencyKey = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,200}$`)

// IdempotencyKey reads the header that makes repeating a request safe.
func IdempotencyKey(r *http.Request) (string, error) {
	key := r.Header.Get("Idempotency-Key")
	if !idempotencyKey.MatchString(key) {
		return "", BadRequest("Idempotency-Key must contain 8 to 200 safe characters")
	}
	return key, nil
}

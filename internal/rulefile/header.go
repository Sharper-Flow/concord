// Package rulefile reads the JSON header shared by committed and candidate rule files.
package rulefile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sharper-flow/concord/internal/payloadschema"
)

const MaxTitleLength = 256

type Header struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Kind      string   `json:"kind"`
	ChangeBy  string   `json:"change-by"`
	AlsoBinds []string `json:"also-binds"`
}

var ruleID = regexp.MustCompile(`^r-[a-z0-9]{6}$`)

// Parse reads one header. Callers check AlsoBinds against the rule's home
// and the Domain registry; neither the body nor its line endings are changed.
func Parse(content []byte) (Header, error) {
	front, ok := SplitFrontMatter(content)
	if !ok {
		return Header{}, fmt.Errorf("open the rule with one closed --- JSON frontmatter block")
	}
	if err := payloadschema.ValidateUniqueJSON(front); err != nil {
		return Header{}, fmt.Errorf("author each rule header key exactly once in valid JSON: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(front, &fields); err != nil || fields == nil {
		return Header{}, fmt.Errorf("author the rule header as one JSON object")
	}
	for key := range fields {
		switch key {
		case "id", "title", "kind", "change-by", "also-binds":
		default:
			return Header{}, fmt.Errorf("remove unknown rule header key %q", key)
		}
	}
	for _, key := range []string{"id", "title", "kind", "change-by"} {
		if _, ok := fields[key]; !ok {
			return Header{}, fmt.Errorf("supply the missing rule header key %q", key)
		}
	}
	var header Header
	if err := json.Unmarshal(front, &header); err != nil {
		return Header{}, fmt.Errorf("use strings for id, title, kind and change-by, and an array of Domain IDs for also-binds: %w", err)
	}
	if _, present := fields["also-binds"]; present && header.AlsoBinds == nil {
		return Header{}, fmt.Errorf("omit also-binds or supply an array of Domain IDs")
	}
	if err := validateHeader(header); err != nil {
		return Header{}, err
	}
	return header, nil
}

func validateHeader(header Header) error {
	if !ruleID.MatchString(header.ID) {
		return fmt.Errorf("use a rule id with r- followed by six lowercase letters or digits")
	}
	if header.Title == "" || utf8.RuneCountInString(header.Title) > MaxTitleLength || strings.TrimSpace(header.Title) != header.Title {
		return fmt.Errorf("use a nonempty trimmed rule title no longer than %d characters", MaxTitleLength)
	}
	switch header.Kind {
	case "lasting", "current", "temporary":
	default:
		return fmt.Errorf("set rule kind to lasting, current or temporary")
	}
	switch header.ChangeBy {
	case "operator":
	case "agent":
		if header.Kind == "lasting" {
			return fmt.Errorf("set change-by to operator for a lasting rule")
		}
	default:
		return fmt.Errorf("set rule change-by to operator or agent")
	}
	return nil
}

// SplitFrontMatter splits the leading --- delimited JSON block from a
// law file. LF and CRLF delimiters parse, as does a closing --- at EOF; the
// raw bytes are never normalized, because the hash covers them verbatim. A
// literal newline followed by --- cannot occur inside JSON, so the first
// closing delimiter ends the block.
func SplitFrontMatter(content []byte) ([]byte, bool) {
	front, _, ok := Split(content)
	return front, ok
}

// Split also returns the unchanged bytes after the closing delimiter.
func Split(content []byte) (front, body []byte, ok bool) {
	rest, ok := trimOpenDelimiter(content)
	if !ok {
		return nil, nil, false
	}
	index, ok := closeDelimiterIndex(rest)
	if !ok {
		return nil, nil, false
	}
	front = bytes.TrimRight(rest[:index], "\r")
	if len(bytes.TrimSpace(front)) == 0 {
		return nil, nil, false
	}
	_, body, _ = bytes.Cut(rest[index:], []byte{'\n'})
	return front, body, true
}

func trimOpenDelimiter(content []byte) ([]byte, bool) {
	if bytes.HasPrefix(content, []byte("---\r\n")) {
		return content[len("---\r\n"):], true
	}
	if bytes.HasPrefix(content, []byte("---\n")) {
		return content[len("---\n"):], true
	}
	return nil, false
}

// closeDelimiterIndex returns the offset of the first line that is
// exactly --- (optionally \r-terminated, LF, CRLF, or EOF-ended).
func closeDelimiterIndex(rest []byte) (int, bool) {
	for position := 0; position+3 <= len(rest); position++ {
		if position > 0 && rest[position-1] != '\n' {
			continue
		}
		if string(rest[position:position+3]) != "---" {
			continue
		}
		switch {
		case position+3 == len(rest):
			return position, true
		case rest[position+3] == '\n':
			return position, true
		case rest[position+3] == '\r' && (position+4 == len(rest) || rest[position+4] == '\n'):
			return position, true
		}
	}
	return 0, false
}

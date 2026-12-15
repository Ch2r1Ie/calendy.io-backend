package repo

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	QuestionName   = "name"
	QuestionEmail  = "email"
	QuestionPhone  = "phone"
	QuestionNotes  = "notes"
	QuestionGuests = "guests"
	QuestionShort  = "short"
	QuestionLong   = "long"
	QuestionNumber = "number"
	QuestionURL    = "url"
	QuestionDate   = "date"
	QuestionCheck  = "checkbox"

	MaxQuestions     = 20
	MaxQuestionLabel = 100
)

var questionID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

type Question struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
	Hidden   bool   `json:"hidden"`
}

type Answer struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Value string `json:"value"`
}

func DefaultQuestions() []Question {
	return []Question{
		{ID: QuestionName, Type: QuestionName, Label: "Your name", Required: true},
		{ID: QuestionEmail, Type: QuestionEmail, Label: "Email", Required: true},
		{ID: QuestionPhone, Type: QuestionPhone, Label: "Mobile phone number", Hidden: true},
		{ID: QuestionGuests, Type: QuestionGuests, Label: "Add guests", Hidden: true},
		{ID: QuestionNotes, Type: QuestionNotes, Label: "Notes"},
	}
}

func CustomQuestion(t string) bool {
	switch t {
	case QuestionShort, QuestionLong, QuestionNumber, QuestionURL, QuestionDate, QuestionCheck:
		return true
	}

	return false
}

func builtIn(t string) bool {
	return t == QuestionName || t == QuestionEmail || t == QuestionPhone || t == QuestionNotes || t == QuestionGuests
}

func NormalizeQuestions(in []Question) (out []Question, ok bool) {
	if len(in) == 0 {
		return DefaultQuestions(), true
	}

	if len(in) > MaxQuestions {
		return nil, false
	}

	seen := map[string]bool{}

	for _, q := range in {
		q.Label = strings.TrimSpace(q.Label)
		if n := utf8.RuneCountInString(q.Label); n < 1 || n > MaxQuestionLabel || seen[q.ID] {
			return nil, false
		}

		switch {
		case builtIn(q.Type):
			if q.ID != q.Type {
				return nil, false
			}
		case CustomQuestion(q.Type):
			if !questionID.MatchString(q.ID) || builtIn(q.ID) {
				return nil, false
			}
		default:
			return nil, false
		}

		if q.Type == QuestionName || q.Type == QuestionEmail {
			q.Required, q.Hidden = true, false
		}

		if q.Hidden {
			q.Required = false
		}

		seen[q.ID] = true
		out = append(out, q)
	}

	for _, d := range DefaultQuestions() {
		if !seen[d.ID] {
			out = append(out, d)
		}
	}

	return notesLast(out), true
}

func notesLast(in []Question) []Question {
	out := make([]Question, 0, len(in))
	var notes []Question

	for _, q := range in {
		if q.Type == QuestionNotes {
			notes = append(notes, q)
		} else {
			out = append(out, q)
		}
	}

	return append(out, notes...)
}

func ParseQuestions(raw []byte) []Question {
	var qs []Question

	if len(raw) == 0 || json.Unmarshal(raw, &qs) != nil {
		return DefaultQuestions()
	}

	if out, ok := NormalizeQuestions(qs); ok {
		return out
	}

	return DefaultQuestions()
}

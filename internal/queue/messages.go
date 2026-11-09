package queue

import (
	"encoding/json"
	"time"
)

// Msg is a tracking history step: a stable code the UI translates,
// its parameters, and the English text kept in the database as fallback.
type Msg struct {
	Code string
	Text string
	Args map[string]string
}

// msg creates a message; kv alternates parameter keys and values.
func msg(code, text string, kv ...string) Msg {
	m := Msg{Code: code, Text: text}
	if len(kv) > 1 {
		m.Args = make(map[string]string, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			m.Args[kv[i]] = kv[i+1]
		}
	}
	return m
}

// argsJSON serialises the parameters for the database ("" if there are none).
func (m Msg) argsJSON() string {
	if len(m.Args) == 0 {
		return ""
	}
	b, err := json.Marshal(m.Args)
	if err != nil {
		return ""
	}
	return string(b)
}

// isoTime formats a time for parameters: the UI shows it in the browser's language and time zone.
func isoTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

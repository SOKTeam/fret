package plugin

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Helpers for carriers that read web pages instead of an API.

var (
	formRe  = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	inputRe = regexp.MustCompile(`(?is)<input\b[^>]*>`)
	attrRe  = regexp.MustCompile(`(?is)\b([\w-]+)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// Form is an HTML form found in a page.
type Form struct {
	Attrs  map[string]string // attributes of the <form> tag (lower-case names, unescaped values)
	Action string
	Inputs map[string]string // named inputs and their values (submit buttons excluded)
}

// Forms returns the forms of a page, in order.
func Forms(page string) []Form {
	var out []Form
	for _, m := range formRe.FindAllStringSubmatch(page, -1) {
		f := Form{Attrs: Attrs(m[1]), Inputs: map[string]string{}}
		f.Action = f.Attrs["action"]
		for _, in := range inputRe.FindAllString(m[2], -1) {
			a := Attrs(in)
			if a["name"] == "" || strings.EqualFold(a["type"], "submit") {
				continue
			}
			f.Inputs[a["name"]] = a["value"]
		}
		out = append(out, f)
	}
	return out
}

// FindForm returns the first form whose attributes or action contain one of the given marks.
func FindForm(page string, marks ...string) (Form, bool) {
	for _, f := range Forms(page) {
		for _, mark := range marks {
			for _, v := range f.Attrs {
				if strings.Contains(v, mark) {
					return f, true
				}
			}
		}
	}
	return Form{}, false
}

// Attrs reads the attributes of an HTML tag: lower-case names, unescaped values.
func Attrs(tag string) map[string]string {
	out := map[string]string{}
	for _, a := range attrRe.FindAllStringSubmatch(tag, -1) {
		v := a[2]
		if v == "" {
			v = a[3]
		}
		out[strings.ToLower(a[1])] = html.UnescapeString(v)
	}
	return out
}

// ParseSize reads a human size such as "1.5 GB", "700,2 MB" or "12 KiB"; -1 if unreadable.
func ParseSize(number, unit string) int64 {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(number), ",", "."), 64)
	if err != nil || f < 0 {
		return -1
	}
	u := strings.ToUpper(strings.TrimSpace(unit))
	u = strings.TrimSuffix(strings.Replace(u, "IB", "B", 1), "YTES")
	mult, ok := map[string]float64{
		"": 1, "B": 1, "BYTE": 1, "BYTES": 1, "O": 1,
		"K": 1 << 10, "KB": 1 << 10, "KO": 1 << 10,
		"M": 1 << 20, "MB": 1 << 20, "MO": 1 << 20,
		"G": 1 << 30, "GB": 1 << 30, "GO": 1 << 30,
		"T": 1 << 40, "TB": 1 << 40, "TO": 1 << 40,
	}[u]
	if !ok {
		return -1
	}
	return int64(f * mult)
}

// Text unescapes and trims a fragment of HTML text.
func Text(s string) string { return strings.TrimSpace(html.UnescapeString(s)) }

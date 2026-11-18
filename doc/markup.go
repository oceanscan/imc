// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

package main

// Renders the small reStructuredText subset used by IMC.xml descriptions.
//
// Blocks: paragraphs, bullet lists (- or *), numbered lists (1.), Markdown
// headings (#), grid tables and the figure and code-block directives.
// Inline: **strong**, *emphasis*, ``literal``, `literal`, :ref:`Message`,
// bare URLs, and CamelCase names of messages, which become links.

import (
	"html"
	"html/template"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markup renders descriptions to HTML.
type Markup struct {
	// Link returns the URL of a message or message group, or "".
	Link func(abbrev string) string
	// Image returns the URL of an image, given its file name.
	Image func(name string) string
	// Self is the message being documented: it is not linked to itself.
	Self string
}

// Dedent expands tabs, removes the common indentation and blank edges.
func Dedent(text string) string {
	text = strings.ReplaceAll(text, "\t", "        ")
	text = strings.ReplaceAll(text, "\r", "")
	lines := strings.Split(strings.Trim(text, "\n"), "\n")
	common := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if n := indent(l); common < 0 || n < common {
			common = n
		}
	}
	for i, l := range lines {
		switch {
		case common <= 0:
		case len(l) >= common:
			lines[i] = l[common:]
		default: // a blank line shorter than the indentation
			lines[i] = ""
		}
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// Render converts a description to HTML.
func (r *Markup) Render(text string) template.HTML {
	text = Dedent(text)
	if text == "" {
		return ""
	}
	var b strings.Builder
	r.blocks(&b, strings.Split(text, "\n"))
	return template.HTML(b.String())
}

// Inline converts one line of text to HTML.
func (r *Markup) Inline(text string) template.HTML {
	return template.HTML(r.inline(text))
}

var (
	directiveRe = regexp.MustCompile(`^\.\.\s+([\w-]+)::\s*(.*)$`)
	headingRe   = regexp.MustCompile(`^#{1,4}\s+(.*)$`)
	bulletRe    = regexp.MustCompile(`^[-*]\s+`)
	numberRe    = regexp.MustCompile(`^\d+[.)]\s+`)
	optionRe    = regexp.MustCompile(`^\s*:\w+:`)
)

func (r *Markup) blocks(b *strings.Builder, lines []string) {
	n := len(lines)
	for i := 0; i < n; {
		line := lines[i]
		s := strings.TrimSpace(line)
		switch {
		case s == "":
			i++

		case strings.HasPrefix(s, "+-") && strings.HasSuffix(s, "+"):
			j := i
			var rows []string
			for j < n {
				t := strings.TrimSpace(lines[j])
				if !strings.HasPrefix(t, "+") && !strings.HasPrefix(t, "|") {
					break
				}
				rows = append(rows, t)
				j++
			}
			r.gridTable(b, rows)
			i = j

		case directiveRe.MatchString(s):
			m := directiveRe.FindStringSubmatch(s)
			j := i + 1
			var body []string
			for j < n && (strings.TrimSpace(lines[j]) == "" || indent(lines[j]) > indent(line)) {
				body = append(body, lines[j])
				j++
			}
			for len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "" {
				body = body[:len(body)-1]
			}
			r.directive(b, m[1], strings.TrimSpace(m[2]), body)
			i = j

		case headingRe.MatchString(s):
			t := strings.TrimSpace(strings.TrimRight(headingRe.FindStringSubmatch(s)[1], ":"))
			b.WriteString(`<h3 class="desc-heading">` + r.inline(t) + `</h3>`)
			i++

		case bulletRe.MatchString(s) || numberRe.MatchString(s):
			marker := bulletRe
			tag := "ul"
			if numberRe.MatchString(s) {
				marker, tag = numberRe, "ol"
			}
			var items []string
			for i < n && strings.TrimSpace(lines[i]) != "" {
				t := strings.TrimSpace(lines[i])
				if loc := marker.FindStringIndex(t); loc != nil {
					items = append(items, t[loc[1]:])
				} else {
					items[len(items)-1] += " " + t
				}
				i++
			}
			b.WriteString("<" + tag + ">")
			for _, it := range items {
				b.WriteString("<li>" + r.inline(it) + "</li>")
			}
			b.WriteString("</" + tag + ">")

		default:
			var para []string
			for i < n {
				t := strings.TrimSpace(lines[i])
				if t == "" || (len(para) > 0 && (bulletRe.MatchString(t) || numberRe.MatchString(t) ||
					strings.HasPrefix(t, ".. ") || strings.HasPrefix(t, "+-"))) {
					break
				}
				para = append(para, t)
				i++
			}
			b.WriteString("<p>" + r.inline(strings.Join(para, " ")) + "</p>")
		}
	}
}

func (r *Markup) directive(b *strings.Builder, name, arg string, body []string) {
	switch name {
	case "figure", "image":
		src := arg[strings.LastIndex(arg, "/")+1:]
		var caption []string
		for _, l := range body {
			if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, ":") {
				caption = append(caption, t)
			}
		}
		alt := strings.Join(caption, " ")
		if alt == "" {
			alt = src
		}
		b.WriteString(`<figure><img src="` + html.EscapeString(r.Image(src)) + `" alt="` +
			html.EscapeString(alt) + `" loading="lazy">`)
		if len(caption) > 0 {
			b.WriteString("<figcaption>" + r.inline(strings.Join(caption, " ")) + "</figcaption>")
		}
		b.WriteString("</figure>")
	case "code-block", "code":
		var code []string
		for _, l := range body {
			if !optionRe.MatchString(l) {
				code = append(code, l)
			}
		}
		text := Dedent(strings.Join(code, "\n"))
		b.WriteString(`<pre class="code"><code>` + html.EscapeString(text) + `</code></pre>`)
	case "note", "warning", "important", "tip":
		b.WriteString(`<div class="callout ` + name + `">`)
		r.blocks(b, strings.Split(Dedent(strings.Join(body, "\n")), "\n"))
		b.WriteString(`</div>`)
	default:
		b.WriteString(`<pre>` + html.EscapeString(Dedent(strings.Join(body, "\n"))) + `</pre>`)
	}
}

func (r *Markup) gridTable(b *strings.Builder, rows []string) {
	var cuts []int
	for k, c := range rows[0] {
		if c == '+' {
			cuts = append(cuts, k)
		}
	}
	hasHeader := false
	for _, row := range rows {
		if strings.HasPrefix(row, "+=") {
			hasHeader = true
		}
	}
	var head, body [][]string
	target := &body
	if hasHeader {
		target = &head
	}
	var cur []string
	for _, row := range rows {
		if strings.HasPrefix(row, "+") {
			if cur != nil {
				*target = append(*target, cur)
				cur = nil
			}
			if strings.HasPrefix(row, "+=") {
				target = &body
			}
			continue
		}
		cells := make([]string, len(cuts)-1)
		for k := 0; k+1 < len(cuts); k++ {
			lo, hi := cuts[k]+1, cuts[k+1]
			if lo > len(row) {
				lo = len(row)
			}
			if hi > len(row) {
				hi = len(row)
			}
			cells[k] = strings.TrimSpace(strings.Trim(row[lo:hi], "|"))
		}
		if cur == nil {
			cur = cells
		} else {
			for k := range cur {
				cur[k] = strings.TrimSpace(cur[k] + " " + cells[k])
			}
		}
	}
	if cur != nil {
		*target = append(*target, cur)
	}
	b.WriteString(`<div class="table-wrap"><table class="desc-table">`)
	if len(head) > 0 {
		b.WriteString("<thead>")
		for _, row := range head {
			b.WriteString("<tr>")
			for _, c := range row {
				b.WriteString("<th>" + r.inline(c) + "</th>")
			}
			b.WriteString("</tr>")
		}
		b.WriteString("</thead>")
	}
	b.WriteString("<tbody>")
	for _, row := range body {
		b.WriteString("<tr>")
		for _, c := range row {
			b.WriteString("<td>" + r.inline(c) + "</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></div>")
}

// Group numbers of inlineRe.
const (
	gRef = 1 + iota
	gRefT
	gLit2
	gLit2T
	gLit1
	gLit1T
	gStrong
	gStrongT
	gEm
	gEmT
	gURL
)

var (
	inlineRe = regexp.MustCompile("(:ref:`([^`]+)`)" +
		"|(``(.+?)``)" +
		"|(`([^`]+)`)" +
		`|(\*\*([^*]+)\*\*)` +
		`|(\*([^*\s](?:[^*]*[^*\s])?)\*)` +
		`|(https?://[^\s<>()]+[^\s<>().,;:!?'"])`)
	camelRe = regexp.MustCompile(`\b[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]*)+\b`)
)

func (r *Markup) inline(s string) string {
	var b strings.Builder
	pos := 0
	for pos < len(s) {
		loc := inlineRe.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			break
		}
		for k := range loc {
			if loc[k] >= 0 {
				loc[k] += pos
			}
		}
		has := func(g int) bool { return loc[2*g] >= 0 }
		grp := func(g int) string { return s[loc[2*g]:loc[2*g+1]] }
		start, end := loc[0], loc[1]

		// Emphasis needs non-word characters around it (Go regexps have no lookaround).
		if has(gEm) {
			before, _ := utf8.DecodeLastRuneInString(s[:start])
			after, _ := utf8.DecodeRuneInString(s[end:])
			if (start > 0 && (isWord(before) || before == '*')) || (end < len(s) && isWord(after)) {
				b.WriteString(r.text(s[pos : start+1]))
				pos = start + 1
				continue
			}
		}

		b.WriteString(r.text(s[pos:start]))
		switch {
		case has(gRef):
			b.WriteString(r.code(strings.TrimSpace(grp(gRefT))))
		case has(gLit2):
			b.WriteString(r.code(grp(gLit2T)))
		case has(gLit1):
			b.WriteString(r.code(grp(gLit1T)))
		case has(gStrong):
			b.WriteString("<strong>" + r.inline(grp(gStrongT)) + "</strong>")
		case has(gEm):
			b.WriteString("<em>" + html.EscapeString(grp(gEmT)) + "</em>")
		case has(gURL):
			u := html.EscapeString(grp(gURL))
			b.WriteString(`<a href="` + u + `" rel="noopener">` + u + `</a>`)
		}
		pos = end
	}
	b.WriteString(r.text(s[pos:]))
	return b.String()
}

// code renders a literal, linked when it names a message or group.
func (r *Markup) code(lit string) string {
	c := "<code>" + html.EscapeString(lit) + "</code>"
	if u := r.Link(strings.TrimSpace(lit)); u != "" && lit != r.Self {
		return `<a class="xref" href="` + html.EscapeString(u) + `">` + c + `</a>`
	}
	return c
}

// text escapes plain text and links the CamelCase names of messages.
func (r *Markup) text(s string) string {
	var b strings.Builder
	pos := 0
	for _, loc := range camelRe.FindAllStringIndex(s, -1) {
		word := s[loc[0]:loc[1]]
		u := r.Link(word)
		if u == "" || word == r.Self {
			continue
		}
		b.WriteString(html.EscapeString(s[pos:loc[0]]))
		b.WriteString(`<a class="xref" href="` + html.EscapeString(u) + `">` + word + `</a>`)
		pos = loc[1]
	}
	b.WriteString(html.EscapeString(s[pos:]))
	return b.String()
}

func isWord(c rune) bool { return c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) }

func indent(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

var plainRe = regexp.MustCompile(":ref:`([^`]+)`|[`*]")

// Summary returns the first sentence of a description, as plain text.
func Summary(text string) string {
	text = Dedent(text)
	if text == "" {
		return ""
	}
	first := strings.SplitN(text, "\n\n", 2)[0]
	if strings.HasPrefix(strings.TrimSpace(first), "#") {
		first = text
	}
	first = plainRe.ReplaceAllStringFunc(first, func(m string) string {
		if strings.HasPrefix(m, ":ref:") {
			return strings.Trim(m[5:], "`")
		}
		return ""
	})
	first = strings.Join(strings.Fields(first), " ")
	const limit = 180
	for k := 0; k < len(first); k++ {
		if c := first[k]; (c == '.' || c == '!' || c == '?') && (k+1 == len(first) || first[k+1] == ' ') {
			if k+1 <= limit {
				return first[:k+1]
			}
			break
		}
	}
	if len(first) > limit {
		cut := strings.LastIndex(first[:limit], " ")
		if cut < 0 {
			cut = limit
		}
		return first[:cut] + "…"
	}
	return first
}

// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

package main

// Writes the documentation site of one version of the specification.

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed templates/*.tmpl
var templateFS embed.FS

//go:embed assets images
var staticFS embed.FS

// Meta describes the version being documented.
type Meta struct {
	ID        string `json:"id"`      // output directory: "current", "imc-5.4.20"
	Label     string `json:"label"`   // shown in the version menu
	Release   string `json:"release"` // version attribute of IMC.xml
	Ref       string `json:"ref"`     // git tag, or "working tree"
	Commit    string `json:"commit"`
	Date      string `json:"date"`
	Generated string `json:"generated"`
}

// Site generates the pages of one version.
type Site struct {
	spec    *Spec
	meta    Meta
	changes *Changes
	xml     []byte
	dir     string
	tmpl    *template.Template
	root    string // relative path from the page being written to the version root
	written int
}

// page is the data given to the layout template.
type page struct {
	Root    string
	Path    string
	Title   string
	Desc    string
	S       *Spec
	V       Meta
	Changes *Changes
	Body    template.HTML
}

// Build writes the site of a version into dir, replacing its contents.
func Build(spec *Spec, meta Meta, changes *Changes, xmlData []byte, dir string) (int, error) {
	s := &Site{spec: spec, meta: meta, changes: changes, xml: xmlData, dir: dir}
	t, err := template.New("site").Funcs(s.funcs()).ParseFS(templateFS, "templates/*.tmpl")
	if err != nil {
		return 0, err
	}
	s.tmpl = t

	if err := os.RemoveAll(dir); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	steps := []func() error{
		s.static, s.index, s.format, s.messageList, s.categories, s.messages,
		s.enumerations, s.groups, s.changesPage, s.legacy, s.navData, s.searchData, s.manifest,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return s.written, err
		}
	}
	return s.written, nil
}

// Template functions --------------------------------------------------------------

func (s *Site) funcs() template.FuncMap {
	return template.FuncMap{
		"md":      func(text string) template.HTML { return s.markup("").Render(text) },
		"mdSelf":  func(text, self string) template.HTML { return s.markup(self).Render(text) },
		"inline":  func(text string) template.HTML { return s.markup("").Inline(text) },
		"summary": Summary,
		"msgURL":  func(m *Message) string { return s.root + "messages/" + m.Abbrev + ".html" },
		"catURL":  func(c *Category) string { return s.root + "category/" + c.Slug + ".html" },
		"refURL": func(r FieldRef) string {
			return s.root + "messages/" + r.Msg.Abbrev + ".html#f-" + r.Field.Abbrev
		},
		"const": Const,
		"hex4":  func(n int) string { return fmt.Sprintf("0x%04X", n) },
		"flagName": func(f string) string {
			if n := s.spec.FlagNames[f]; n != "" {
				return n
			}
			return f
		},
		"preview": func(c *Category, n int) []*Message {
			if len(c.Messages) <= n {
				return c.Messages
			}
			return c.Messages[:n]
		},
		"sub":      func(a, b int) int { return a - b },
		"plural":   plural,
		"unitName": s.spec.UnitName,
		"fieldViews": func(fields []*Field, offsets bool) []fieldView {
			return s.fieldViews(fields, offsets)
		},
		"guide": s.guide,
		// ftable is the data of the "fieldtable" template.
		"ftable": func(fields []*Field, offsets, fixed bool) any {
			return struct {
				Root    string
				Fields  []fieldView
				Offsets bool
				Fixed   bool
			}{s.root, s.fieldViews(fields, offsets), offsets, fixed}
		},
		// strip is the data of the "strip" template; parts are header, payload or footer.
		"strip": func(label string, parts ...any) any {
			var segs []segment
			for k := 0; k+2 < len(parts); k += 3 {
				segs = append(segs, s.strip(parts[k].([]*Field), parts[k+1].(string), parts[k+2].(bool))...)
			}
			return struct {
				Label    string
				Segments []segment
			}{label, segs}
		},
		"payload": func() []*Field {
			return []*Field{{Abbrev: "payload", Type: "message data", Size: Variable}}
		},
	}
}

func (s *Site) markup(self string) *Markup {
	return &Markup{Link: s.link, Image: func(n string) string { return s.root + "images/" + n }, Self: self}
}

// link resolves a name used in a description to a URL.
func (s *Site) link(name string) string {
	switch {
	case s.spec.Message(name) != nil:
		return s.root + "messages/" + name + ".html"
	case s.spec.Group(name) != nil:
		return s.root + "groups.html#" + name
	case s.spec.Def(name) != nil:
		return s.root + "enumerations.html#" + name
	}
	return ""
}

// Views ---------------------------------------------------------------------------

type valueView struct {
	ID    string
	Const string
	Name  string
	Desc  template.HTML
}

type fieldView struct {
	F        *Field
	Offset   string
	Type     template.HTML
	Unit     string
	UnitName string
	Range    string
	Desc     template.HTML
	Values   []valueView
	DefURL   string
	DefName  string
	Collapse bool
}

func (s *Site) fieldViews(fields []*Field, offsets bool) []fieldView {
	var out []fieldView
	for _, f := range fields {
		v := fieldView{F: f, Unit: f.Unit, UnitName: s.spec.UnitName(f.Unit), Range: f.Range()}
		if offsets {
			if f.Offset == Variable {
				v.Offset = "var"
			} else {
				v.Offset = strconv.Itoa(f.Offset)
			}
		}
		v.Type = s.typeHTML(f)
		self := ""
		if f.Msg != nil {
			self = f.Msg.Abbrev
		}
		v.Desc = s.markup(self).Render(f.Description)
		for _, val := range f.Values {
			v.Values = append(v.Values, valueView{
				ID: val.ID, Const: Const(f.Prefix, val.Abbrev), Name: val.Name,
				Desc: s.markup(self).Render(val.Description),
			})
		}
		if f.Def != nil {
			v.DefURL = s.root + "enumerations.html#" + f.Def.Abbrev
			v.DefName = f.Def.Abbrev
		}
		v.Collapse = len(v.Values) > 8 || f.Def != nil
		out = append(out, v)
	}
	return out
}

func (s *Site) typeHTML(f *Field) template.HTML {
	t := html.EscapeString(f.Type)
	if f.Type != "message" && f.Type != "message-list" {
		return template.HTML(`<code class="type">` + t + `</code>`)
	}
	target := `<span class="muted">any</span>`
	if f.MessageType != "" {
		name := html.EscapeString(f.MessageType)
		if u := s.link(f.MessageType); u != "" {
			target = `<a href="` + html.EscapeString(u) + `">` + name + `</a>`
		} else {
			target = name
		}
	}
	return template.HTML(`<code class="type">` + t + `&lt;` + target + `&gt;</code>`)
}

type segment struct {
	Label string
	Title string
	Grow  int
	Var   bool
	Href  string
	Part  string // header, payload or footer
}

// strip lays fields out as a bar whose segments are proportional to their size.
func (s *Site) strip(fields []*Field, part string, link bool) []segment {
	var out []segment
	for _, f := range fields {
		seg := segment{Label: f.Abbrev, Part: part, Grow: f.Size}
		if f.Size == Variable {
			seg.Var = true
			seg.Grow = 4
			seg.Title = fmt.Sprintf("%s · %s · variable size", f.Abbrev, f.Type)
		} else {
			seg.Title = fmt.Sprintf("%s · %s · %s", f.Abbrev, f.Type, plural(f.Size, "byte"))
		}
		if link {
			seg.Href = "#f-" + f.Abbrev
		}
		out = append(out, seg)
	}
	return out
}

type refView struct {
	Ref FieldRef
	URL string
}

// Pages ---------------------------------------------------------------------------

func (s *Site) render(path, title, desc, name string, data any) error {
	depth := strings.Count(path, "/")
	s.root = strings.Repeat("../", depth)
	var body bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&body, name, data); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	p := page{Root: s.root, Path: path, Title: title, Desc: desc, S: s.spec, V: s.meta,
		Changes: s.changes, Body: template.HTML(body.String())}
	var out bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&out, "layout", p); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return s.write(path, out.Bytes())
}

func (s *Site) write(path string, data []byte) error {
	full := filepath.Join(s.dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	s.written++
	return os.WriteFile(full, data, 0o644)
}

type ctx struct {
	Root    string
	S       *Spec
	V       Meta
	Changes *Changes
}

func (s *Site) ctx() ctx { return ctx{Root: s.root, S: s.spec, V: s.meta, Changes: s.changes} }

func (s *Site) static() error {
	err := fs.WalkDir(staticFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := staticFS.ReadFile(path)
		if err != nil {
			return err
		}
		return s.write(path, data)
	})
	if err != nil {
		return err
	}
	return s.write("IMC.xml", s.xml)
}

func (s *Site) index() error {
	s.root = ""
	return s.render("index.html", "Overview", Summary(s.spec.Description), "index", s.ctx())
}

func (s *Site) format() error {
	s.root = ""
	return s.render("format.html", "Message format",
		"Packet layout, header, footer, field types, serialization and units of IMC.", "format", s.ctx())
}

func (s *Site) messageList() error {
	s.root = ""
	return s.render("messages.html", "All messages", "Every IMC message by identification number.",
		"messages", struct {
			ctx
			List []*Message
		}{s.ctx(), s.spec.MessagesByID()})
}

func (s *Site) categories() error {
	for _, c := range s.spec.Categories {
		s.root = "../"
		err := s.render("category/"+c.Slug+".html", c.Name+" messages",
			fmt.Sprintf("The %d IMC messages of the %s category.", len(c.Messages), c.Name),
			"category", struct {
				ctx
				C *Category
			}{s.ctx(), c})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Site) messages() error {
	for _, c := range s.spec.Categories {
		for k, m := range c.Messages {
			s.root = "../"
			v := struct {
				ctx
				M          *Message
				Prev, Next *Message
				Embedded   []refView
				Packet     int
			}{ctx: s.ctx(), M: m}
			if k > 0 {
				v.Prev = c.Messages[k-1]
			}
			if k+1 < len(c.Messages) {
				v.Next = c.Messages[k+1]
			}
			v.Packet = s.spec.HeaderSize() + m.MinSize + s.spec.FooterSize()
			for _, r := range m.EmbeddedIn {
				v.Embedded = append(v.Embedded, refView{Ref: r,
					URL: "../messages/" + r.Msg.Abbrev + ".html#f-" + r.Field.Abbrev})
			}
			desc := Summary(m.Description)
			if desc == "" {
				desc = m.Name + " IMC message."
			}
			if err := s.render("messages/"+m.Abbrev+".html", m.Abbrev, desc, "message", v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Site) enumerations() error {
	s.root = ""
	return s.render("enumerations.html", "Enumerations and bitfields",
		"Enumerations and bitfields shared by several IMC fields.", "enumerations", s.ctx())
}

func (s *Site) groups() error {
	s.root = ""
	return s.render("groups.html", "Message groups",
		"Message groups: sets of messages accepted where the group is named.", "groups", s.ctx())
}

func (s *Site) changesPage() error {
	s.root = ""
	return s.render("changes.html", "Changes", "What changed in this version of IMC.", "changes", s.ctx())
}

// legacy writes redirects from the page names of the old Sphinx documentation.
func (s *Site) legacy() error {
	write := func(path, fallback string, anchors map[string]string) error {
		m, _ := json.Marshal(anchors)
		page := `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Moved</title>` +
			`<meta name="robots" content="noindex">` +
			`<script>(function(){var m=` + string(m) + `;var h=location.hash.slice(1).toLowerCase();` +
			`location.replace(m[h]?"messages/"+m[h]+".html":"` + fallback + `");})();</script>` +
			`<noscript><meta http-equiv="refresh" content="0; url=` + html.EscapeString(fallback) + `"></noscript>` +
			`</head><body><p>This page moved to <a href="` + html.EscapeString(fallback) + `">` +
			html.EscapeString(fallback) + `</a>.</p></body></html>`
		return s.write(path, []byte(page))
	}
	for _, c := range s.spec.Categories {
		anchors := map[string]string{}
		for _, m := range c.Messages {
			anchors[strings.ToLower(m.Abbrev)] = m.Abbrev
			anchors[slug(m.Name)] = m.Abbrev
		}
		if err := write(c.Name+".html", "category/"+c.Slug+".html", anchors); err != nil {
			return err
		}
	}
	for path, to := range map[string]string{
		"Message Format.html": "format.html", "genindex.html": "messages.html", "search.html": "messages.html",
	} {
		if err := write(path, to, map[string]string{}); err != nil {
			return err
		}
	}
	return nil
}

// guide lists the pages that are not about one message or category.
func (s *Site) guide() [][2]string {
	g := [][2]string{
		{"Overview", "index.html"},
		{"Message format", "format.html"},
		{"All messages", "messages.html"},
		{"Enumerations & bitfields", "enumerations.html"},
	}
	if len(s.spec.Groups) > 0 {
		g = append(g, [2]string{"Message groups", "groups.html"})
	}
	if s.changes != nil {
		g = append(g, [2]string{"Changes", "changes.html"})
	}
	return g
}

func (s *Site) navData() error {
	type cat struct {
		Name string  `json:"n"`
		Slug string  `json:"s"`
		Msgs [][]any `json:"m"`
	}
	nav := struct {
		Guide [][2]string `json:"guide"`
		Cats  []cat       `json:"cats"`
	}{Guide: s.guide()}
	for _, c := range s.spec.Categories {
		nc := cat{Name: c.Name, Slug: c.Slug}
		for _, m := range c.Messages {
			flags := ""
			if m.Deprecated() {
				flags = "d"
			}
			nc.Msgs = append(nc.Msgs, []any{m.Abbrev, m.ID, m.Name, flags})
		}
		nav.Cats = append(nav.Cats, nc)
	}
	return s.writeJS("nav.js", "IMC_NAV", nav)
}

func (s *Site) searchData() error {
	// Entries are [kind, label, detail, path, id].
	var e [][]any
	for _, g := range s.guide() {
		e = append(e, []any{"page", g[0], "Page", g[1], ""})
	}
	for _, c := range s.spec.Categories {
		e = append(e, []any{"category", c.Name, plural(len(c.Messages), "message"), "category/" + c.Slug + ".html", ""})
	}
	for _, m := range s.spec.Messages {
		path := "messages/" + m.Abbrev + ".html"
		e = append(e, []any{"message", m.Abbrev, fmt.Sprintf("%s · #%d · %s", m.Name, m.ID, m.Category.Name), path, strconv.Itoa(m.ID)})
		for _, f := range m.Fields {
			fp := path + "#f-" + f.Abbrev
			e = append(e, []any{"field", m.Abbrev + "." + f.Abbrev, f.Name + " · " + f.Type, fp, ""})
			if f.Def == nil {
				for _, v := range f.Values {
					e = append(e, []any{"constant", Const(f.Prefix, v.Abbrev),
						fmt.Sprintf("%s.%s = %s · %s", m.Abbrev, f.Abbrev, v.ID, v.Name), fp, ""})
				}
			}
		}
	}
	for _, list := range [][]*Def{s.spec.Enums, s.spec.Bitfields} {
		for _, d := range list {
			kind := "Enumeration"
			if d.Kind == "bitfield" {
				kind = "Bitfield"
			}
			p := "enumerations.html#" + d.Abbrev
			e = append(e, []any{"type", d.Abbrev, kind + " · " + d.Name, p, ""})
			for _, v := range d.Values {
				e = append(e, []any{"constant", Const(d.Prefix, v.Abbrev), d.Abbrev + " = " + v.ID + " · " + v.Name, p, ""})
			}
		}
	}
	for _, g := range s.spec.Groups {
		e = append(e, []any{"group", g.Abbrev, "Message group · " + plural(len(g.Members), "message"), "groups.html#" + g.Abbrev, ""})
	}
	return s.writeJS("search.js", "IMC_SEARCH", e)
}

func (s *Site) writeJS(path, name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.write(path, []byte("window."+name+"="+string(data)+";\n"))
}

// manifest records the version so that the version menu can list it.
func (s *Site) manifest() error {
	cats := []string{}
	for _, c := range s.spec.Categories {
		cats = append(cats, c.Slug)
	}
	msgs := []string{}
	for _, m := range s.spec.Messages {
		msgs = append(msgs, m.Abbrev)
	}
	data, err := json.MarshalIndent(struct {
		Meta
		Categories []string `json:"categories"`
		Messages   []string `json:"messages"`
	}{s.meta, cats, msgs}, "", " ")
	if err != nil {
		return err
	}
	return s.write("version.json", data)
}

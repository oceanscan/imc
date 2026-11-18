// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

package main

// Compares two versions of the specification.

import (
	"fmt"
	"html"
	"html/template"
	"sort"
	"strings"
)

// Changes lists what changed between two versions.
type Changes struct {
	From     string // label of the older version
	Added    []*Message
	Removed  []*Message
	Modified []MessageChange
	Defs     []DefChange
	Header   bool // the header or footer changed
}

// MessageChange is a list of changes to one message.
type MessageChange struct {
	Msg   *Message
	Wire  bool // the payload layout changed
	Items []template.HTML
}

// DefChange is a list of changes to one global enumeration or bitfield.
type DefChange struct {
	Def   *Def
	Added bool
	Items []template.HTML
}

// Empty tells if nothing changed.
func (c *Changes) Empty() bool {
	return len(c.Added) == 0 && len(c.Removed) == 0 && len(c.Modified) == 0 && len(c.Defs) == 0 && !c.Header
}

// WireCount is the number of modified messages whose layout changed.
func (c *Changes) WireCount() int {
	n := 0
	for _, m := range c.Modified {
		if m.Wire {
			n++
		}
	}
	return n
}

func code(s string) string { return "<code>" + html.EscapeString(s) + "</code>" }

func item(format string, args ...any) template.HTML {
	return template.HTML(fmt.Sprintf(format, args...))
}

// Diff compares the old specification with the new one.
func Diff(old, cur *Spec, from string) *Changes {
	c := &Changes{From: from}
	matched := map[*Message]bool{}

	for _, m := range cur.Messages {
		o := old.Message(m.Abbrev)
		if o == nil {
			// Renamed: same identification number, new abbreviation.
			if p := old.byID[m.ID]; p != nil && cur.Message(p.Abbrev) == nil {
				o = p
			}
		}
		if o == nil {
			c.Added = append(c.Added, m)
			continue
		}
		matched[o] = true
		if mc := diffMessage(o, m); len(mc.Items) > 0 {
			c.Modified = append(c.Modified, mc)
		}
	}
	for _, o := range old.Messages {
		if !matched[o] {
			c.Removed = append(c.Removed, o)
		}
	}
	sort.Slice(c.Added, func(i, j int) bool { return c.Added[i].ID < c.Added[j].ID })
	sort.Slice(c.Removed, func(i, j int) bool { return c.Removed[i].ID < c.Removed[j].ID })
	sort.SliceStable(c.Modified, func(i, j int) bool { return c.Modified[i].Msg.ID < c.Modified[j].Msg.ID })

	for _, list := range [][]*Def{cur.Enums, cur.Bitfields} {
		for _, d := range list {
			o := old.Def(d.Abbrev)
			if o == nil {
				c.Defs = append(c.Defs, DefChange{Def: d, Added: true})
				continue
			}
			if items := diffValues(o.Values, d.Values, d.Prefix); len(items) > 0 {
				c.Defs = append(c.Defs, DefChange{Def: d, Items: items})
			}
		}
	}
	c.Header = layout(old.Header) != layout(cur.Header) || layout(old.Footer) != layout(cur.Footer)
	return c
}

func layout(fields []*Field) string {
	var parts []string
	for _, f := range fields {
		parts = append(parts, f.Abbrev+":"+f.Type+":"+f.MessageType)
	}
	return strings.Join(parts, ",")
}

func diffMessage(o, m *Message) MessageChange {
	mc := MessageChange{Msg: m}
	add := func(h template.HTML) { mc.Items = append(mc.Items, h) }

	if o.Abbrev != m.Abbrev {
		add(item("Renamed from %s.", code(o.Abbrev)))
	}
	if o.ID != m.ID {
		mc.Wire = true
		add(item("Identification number changed from %d to %d.", o.ID, m.ID))
	}
	if o.Name != m.Name {
		add(item("Name changed from “%s” to “%s”.", html.EscapeString(o.Name), html.EscapeString(m.Name)))
	}
	if o.Category.Name != m.Category.Name {
		add(item("Moved from category %s to %s.", html.EscapeString(o.Category.Name), html.EscapeString(m.Category.Name)))
	}
	if !o.Deprecated() && m.Deprecated() {
		add(item("Deprecated."))
	}
	if o.Deprecated() && !m.Deprecated() {
		add(item("No longer deprecated."))
	}
	if o.Periodic() != m.Periodic() {
		if m.Periodic() {
			add(item("Now flagged as periodic."))
		} else {
			add(item("No longer flagged as periodic."))
		}
	}
	if strings.Join(o.Source, ",") != strings.Join(m.Source, ",") {
		add(item("Source changed from %s to %s.", orNone(o.Source), orNone(m.Source)))
	}
	if Dedent(o.Description) != Dedent(m.Description) {
		add(item("Description updated."))
	}

	if layout(o.Fields) != layout(m.Fields) {
		mc.Wire = true
	}
	oldF := map[string]*Field{}
	for _, f := range o.Fields {
		oldF[f.Abbrev] = f
	}
	newF := map[string]bool{}
	var docs []string
	for _, f := range m.Fields {
		newF[f.Abbrev] = true
		of := oldF[f.Abbrev]
		if of == nil {
			add(item("Field %s (%s) added.", code(f.Abbrev), code(f.Type)))
			continue
		}
		if of.Type != f.Type {
			add(item("Field %s: type changed from %s to %s.", code(f.Abbrev), code(of.Type), code(f.Type)))
		}
		if of.MessageType != f.MessageType {
			add(item("Field %s: message type changed from %s to %s.", code(f.Abbrev),
				code(orAny(of.MessageType)), code(orAny(f.MessageType))))
		}
		if of.Unit != f.Unit {
			add(item("Field %s: unit changed from %s to %s.", code(f.Abbrev), code(orDash(of.Unit)), code(orDash(f.Unit))))
		}
		if of.Range() != f.Range() {
			add(item("Field %s: range changed from %s to %s.", code(f.Abbrev),
				html.EscapeString(orDash(of.Range())), html.EscapeString(orDash(f.Range()))))
		}
		if of.Name != f.Name {
			add(item("Field %s renamed from “%s” to “%s”.", code(f.Abbrev), html.EscapeString(of.Name), html.EscapeString(f.Name)))
		}
		if f.Def == nil {
			for _, v := range diffValues(of.Values, f.Values, f.Prefix) {
				add(item("Field %s: %s", code(f.Abbrev), v))
			}
		} else if of.Def == nil || of.Def.Abbrev != f.Def.Abbrev {
			add(item("Field %s now uses %s.", code(f.Abbrev), code(f.Def.Abbrev)))
		}
		if Dedent(of.Description) != Dedent(f.Description) {
			docs = append(docs, code(f.Abbrev))
		}
	}
	for _, f := range o.Fields {
		if !newF[f.Abbrev] {
			add(item("Field %s removed.", code(f.Abbrev)))
		}
	}
	if len(docs) > 0 {
		add(item("Description of %s updated.", strings.Join(docs, ", ")))
	}
	if mc.Wire && len(o.Fields) == len(m.Fields) {
		same := true
		for k := range o.Fields {
			if _, ok := oldF[m.Fields[k].Abbrev]; !ok || o.Fields[k].Abbrev != m.Fields[k].Abbrev {
				same = false
			}
		}
		if !same && sameSet(o.Fields, m.Fields) {
			add(item("Fields reordered."))
		}
	}
	return mc
}

func sameSet(a, b []*Field) bool {
	set := map[string]int{}
	for _, f := range a {
		set[f.Abbrev]++
	}
	for _, f := range b {
		set[f.Abbrev]--
	}
	for _, n := range set {
		if n != 0 {
			return false
		}
	}
	return true
}

func diffValues(old, cur []Value, prefix string) []template.HTML {
	var out []template.HTML
	byAbbrev := map[string]Value{}
	for _, v := range old {
		byAbbrev[v.Abbrev] = v
	}
	seen := map[string]bool{}
	for _, v := range cur {
		seen[v.Abbrev] = true
		o, ok := byAbbrev[v.Abbrev]
		switch {
		case !ok:
			out = append(out, item("value %s = %s added.", code(Const(prefix, v.Abbrev)), html.EscapeString(v.ID)))
		case o.Num != v.Num:
			out = append(out, item("value %s changed from %s to %s.", code(Const(prefix, v.Abbrev)),
				html.EscapeString(o.ID), html.EscapeString(v.ID)))
		}
	}
	for _, v := range old {
		if !seen[v.Abbrev] {
			out = append(out, item("value %s removed.", code(Const(prefix, v.Abbrev))))
		}
	}
	return out
}

func orNone(list []string) string {
	if len(list) == 0 {
		return "none"
	}
	return html.EscapeString(strings.Join(list, ", "))
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func orAny(s string) string {
	if s == "" {
		return "any"
	}
	return s
}

// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

package main

import (
	"encoding/xml"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// XML schema (IMC.xml) -------------------------------------------------------

type xValue struct {
	ID          string `xml:"id,attr"`
	Name        string `xml:"name,attr"`
	Abbrev      string `xml:"abbrev,attr"`
	Description string `xml:"description"`
}

type xField struct {
	Name        string   `xml:"name,attr"`
	Abbrev      string   `xml:"abbrev,attr"`
	Type        string   `xml:"type,attr"`
	Unit        string   `xml:"unit,attr"`
	Min         string   `xml:"min,attr"`
	Max         string   `xml:"max,attr"`
	Value       string   `xml:"value,attr"`
	Fixed       string   `xml:"fixed,attr"`
	Prefix      string   `xml:"prefix,attr"`
	EnumDef     string   `xml:"enum-def,attr"`
	BitfieldDef string   `xml:"bitfield-def,attr"`
	MessageType string   `xml:"message-type,attr"`
	Note        string   `xml:"note,attr"`
	Description string   `xml:"description"`
	Values      []xValue `xml:"value"`
}

type xType struct {
	Name        string `xml:"name,attr"`
	Size        string `xml:"size,attr"`
	Description string `xml:"description"`
}

type xDef struct {
	Name   string   `xml:"name,attr"`
	Abbrev string   `xml:"abbrev,attr"`
	Prefix string   `xml:"prefix,attr"`
	Values []xValue `xml:"value"`
}

type xMessage struct {
	ID          string   `xml:"id,attr"`
	Name        string   `xml:"name,attr"`
	Abbrev      string   `xml:"abbrev,attr"`
	Source      string   `xml:"source,attr"`
	Flags       string   `xml:"flags,attr"`
	Category    string   `xml:"category,attr"`
	Stable      string   `xml:"stable,attr"`
	UsedBy      string   `xml:"used-by,attr"`
	Description string   `xml:"description"`
	Fields      []xField `xml:"field"`
}

type xSpec struct {
	XMLName     xml.Name `xml:"messages"`
	Name        string   `xml:"name,attr"`
	LongName    string   `xml:"long-name,attr"`
	Version     string   `xml:"version,attr"`
	Description string   `xml:"description"`
	Types       struct {
		Description string  `xml:"description"`
		Types       []xType `xml:"type"`
	} `xml:"types"`
	Serialization struct {
		Description string  `xml:"description"`
		Types       []xType `xml:"type"`
	} `xml:"serialization"`
	Header struct {
		Description string   `xml:"description"`
		Fields      []xField `xml:"field"`
	} `xml:"header"`
	Footer struct {
		Description string   `xml:"description"`
		Fields      []xField `xml:"field"`
	} `xml:"footer"`
	Units struct {
		Description string `xml:"description"`
		Units       []struct {
			Abbrev string `xml:"abbrev,attr"`
			Name   string `xml:"name,attr"`
		} `xml:"unit"`
	} `xml:"units"`
	Flags []struct {
		Abbrev string `xml:"abbrev,attr"`
		Name   string `xml:"name,attr"`
	} `xml:"flags>flag"`
	// Before the 'category' attribute existed, categories were ranges of IDs.
	LegacyGroups []struct {
		Name string `xml:"name,attr"`
		Min  string `xml:"min,attr"`
		Max  string `xml:"max,attr"`
	} `xml:"groups>group"`
	Enums         []xDef `xml:"enumerations>def"`
	Bitfields     []xDef `xml:"bitfields>def"`
	MessageGroups []struct {
		Name    string `xml:"name,attr"`
		Abbrev  string `xml:"abbrev,attr"`
		Members []struct {
			Abbrev string `xml:"abbrev,attr"`
		} `xml:"message-type"`
	} `xml:"message-groups>message-group"`
	Messages []xMessage `xml:"message"`
}

// Model -----------------------------------------------------------------------

// Variable is the size of a field whose length is only known on the wire.
const Variable = -1

// Value is an entry of an enumeration or bitfield.
type Value struct {
	ID          string
	Num         uint64
	Name        string
	Abbrev      string
	Description string
}

// Def is a global enumeration or bitfield shared by several fields.
type Def struct {
	Kind   string // "enum" or "bitfield"
	Name   string
	Abbrev string
	Prefix string
	Values []Value
	UsedBy []FieldRef
}

// Field is a message, header or footer field.
type Field struct {
	Name        string
	Abbrev      string
	Type        string
	Unit        string
	Min         string
	Max         string
	Default     string
	Fixed       bool
	MessageType string
	Note        string
	Description string
	Size        int // bytes, or Variable
	Offset      int // bytes from the payload start, or Variable
	Kind        string
	Prefix      string
	Values      []Value
	Def         *Def
	Msg         *Message
}

// FieldRef points at a field of a message, optionally through a group.
type FieldRef struct {
	Msg   *Message
	Field *Field
	Via   *Group
}

// Message is an IMC message definition.
type Message struct {
	ID          int
	Name        string
	Abbrev      string
	Category    *Category
	Description string
	Source      []string
	Flags       []string
	Unstable    bool
	UsedBy      []string
	Fields      []*Field
	FixedSize   int  // bytes taken by fixed size fields
	Variable    bool // has at least one variable size field
	MinSize     int  // smallest valid payload
	Groups      []*Group
	EmbeddedIn  []FieldRef
}

// Deprecated tells if the message carries the 'deprecated' flag.
func (m *Message) Deprecated() bool { return m.HasFlag("deprecated") }

// Periodic tells if the message carries the 'periodic' flag.
func (m *Message) Periodic() bool { return m.HasFlag("periodic") }

// HasFlag tells if the message carries a flag.
func (m *Message) HasFlag(f string) bool {
	for _, x := range m.Flags {
		if x == f {
			return true
		}
	}
	return false
}

// Group is a message group: messages that may be used where the group is.
type Group struct {
	Name    string
	Abbrev  string
	Members []*Message
	Missing []string
	UsedBy  []FieldRef
}

// Category is a set of messages documented together.
type Category struct {
	Name     string
	Slug     string
	Messages []*Message
}

// TypeInfo describes a field type.
type TypeInfo struct {
	Name          string
	Size          int
	Description   string
	Serialization string
}

// Unit is a unit of measure.
type Unit struct {
	Abbrev string
	Name   string
}

// Spec is a parsed IMC.xml.
type Spec struct {
	Name, LongName, Version string
	Description             string
	TypesDescription        string
	SerialDescription       string
	Types                   []*TypeInfo
	HeaderDescription       string
	Header                  []*Field
	FooterDescription       string
	Footer                  []*Field
	UnitsDescription        string
	Units                   []Unit
	FlagNames               map[string]string
	Enums                   []*Def
	Bitfields               []*Def
	Groups                  []*Group
	Messages                []*Message
	Categories              []*Category

	types  map[string]*TypeInfo
	units  map[string]string
	byName map[string]*Message
	groups map[string]*Group
	defs   map[string]*Def
	byID   map[int]*Message
}

// HeaderSize is the size of the packet header.
func (s *Spec) HeaderSize() int { return sumSizes(s.Header) }

// FooterSize is the size of the packet footer.
func (s *Spec) FooterSize() int { return sumSizes(s.Footer) }

// Message returns the message with an abbreviation, or nil.
func (s *Spec) Message(abbrev string) *Message { return s.byName[abbrev] }

// Group returns the message group with an abbreviation, or nil.
func (s *Spec) Group(abbrev string) *Group { return s.groups[abbrev] }

// Def returns the enumeration or bitfield with an abbreviation, or nil.
func (s *Spec) Def(abbrev string) *Def { return s.defs[abbrev] }

// UnitName returns the long name of a unit, or "".
func (s *Spec) UnitName(abbrev string) string { return s.units[abbrev] }

// Type returns information on a field type, or nil.
func (s *Spec) Type(name string) *TypeInfo { return s.types[name] }

// MessagesByID returns the messages sorted by identification number.
func (s *Spec) MessagesByID() []*Message {
	out := append([]*Message(nil), s.Messages...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func sumSizes(fields []*Field) int {
	n := 0
	for _, f := range fields {
		if f.Size > 0 {
			n += f.Size
		}
	}
	return n
}

// Parsing ---------------------------------------------------------------------

// Parse reads an IMC.xml document.
func Parse(data []byte) (*Spec, error) {
	var x xSpec
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("parsing IMC.xml: %w", err)
	}
	s := &Spec{
		Name:              x.Name,
		LongName:          x.LongName,
		Version:           strings.TrimSpace(x.Version),
		Description:       x.Description,
		TypesDescription:  x.Types.Description,
		SerialDescription: x.Serialization.Description,
		HeaderDescription: x.Header.Description,
		FooterDescription: x.Footer.Description,
		UnitsDescription:  x.Units.Description,
		FlagNames:         map[string]string{},
		types:             map[string]*TypeInfo{},
		units:             map[string]string{},
		byName:            map[string]*Message{},
		groups:            map[string]*Group{},
		defs:              map[string]*Def{},
		byID:              map[int]*Message{},
	}
	if s.Name == "" {
		s.Name = "IMC"
	}
	if s.LongName == "" {
		s.LongName = "Inter-Module Communication"
	}

	for _, t := range x.Types.Types {
		size := Variable
		if n, err := strconv.Atoi(strings.TrimSpace(t.Size)); err == nil {
			size = n
		}
		ti := &TypeInfo{Name: t.Name, Size: size, Description: t.Description}
		s.Types = append(s.Types, ti)
		s.types[t.Name] = ti
	}
	for _, t := range x.Serialization.Types {
		if ti := s.types[t.Name]; ti != nil {
			ti.Serialization = t.Description
		}
	}
	for _, u := range x.Units.Units {
		s.Units = append(s.Units, Unit{Abbrev: u.Abbrev, Name: u.Name})
		s.units[u.Abbrev] = u.Name
	}
	for _, f := range x.Flags {
		s.FlagNames[f.Abbrev] = f.Name
	}
	for _, d := range x.Enums {
		s.addDef("enum", d)
	}
	for _, d := range x.Bitfields {
		s.addDef("bitfield", d)
	}

	s.Header = s.fields(x.Header.Fields, nil)
	s.Footer = s.fields(x.Footer.Fields, nil)

	cats := map[string]*Category{}
	for _, xm := range x.Messages {
		id, err := strconv.Atoi(strings.TrimSpace(xm.ID))
		if err != nil {
			return nil, fmt.Errorf("message %q: invalid id %q", xm.Abbrev, xm.ID)
		}
		m := &Message{
			ID:          id,
			Name:        strings.TrimSpace(xm.Name),
			Abbrev:      strings.TrimSpace(xm.Abbrev),
			Description: xm.Description,
			Source:      splitList(xm.Source),
			Flags:       splitList(xm.Flags),
			Unstable:    strings.EqualFold(strings.TrimSpace(xm.Stable), "false"),
			UsedBy:      splitList(xm.UsedBy),
		}
		m.Fields = s.fields(xm.Fields, m)
		m.MinSize = 0
		for _, f := range m.Fields {
			if f.Size == Variable {
				m.Variable = true
				m.MinSize += 2
			} else {
				m.FixedSize += f.Size
				m.MinSize += f.Size
			}
		}

		catName := strings.TrimSpace(xm.Category)
		if catName == "" {
			catName = legacyCategory(x, id)
		}
		c := cats[catName]
		if c == nil {
			c = &Category{Name: catName, Slug: slug(catName)}
			cats[catName] = c
			s.Categories = append(s.Categories, c)
		}
		m.Category = c
		c.Messages = append(c.Messages, m)

		s.Messages = append(s.Messages, m)
		s.byName[m.Abbrev] = m
		s.byID[m.ID] = m
	}

	for _, xg := range x.MessageGroups {
		g := &Group{Name: xg.Name, Abbrev: xg.Abbrev}
		for _, mt := range xg.Members {
			if m := s.byName[mt.Abbrev]; m != nil {
				g.Members = append(g.Members, m)
				m.Groups = append(m.Groups, g)
			} else {
				g.Missing = append(g.Missing, mt.Abbrev)
			}
		}
		s.Groups = append(s.Groups, g)
		s.groups[g.Abbrev] = g
	}

	// Cross references.
	for _, m := range s.Messages {
		for _, f := range m.Fields {
			ref := FieldRef{Msg: m, Field: f}
			if f.Def != nil {
				f.Def.UsedBy = append(f.Def.UsedBy, ref)
			}
			if f.MessageType == "" {
				continue
			}
			if t := s.byName[f.MessageType]; t != nil {
				t.EmbeddedIn = append(t.EmbeddedIn, ref)
			}
			if g := s.groups[f.MessageType]; g != nil {
				g.UsedBy = append(g.UsedBy, ref)
				for _, t := range g.Members {
					t.EmbeddedIn = append(t.EmbeddedIn, FieldRef{Msg: m, Field: f, Via: g})
				}
			}
		}
	}
	return s, nil
}

func (s *Spec) addDef(kind string, d xDef) {
	def := &Def{Kind: kind, Name: d.Name, Abbrev: d.Abbrev, Prefix: d.Prefix, Values: values(d.Values)}
	if kind == "enum" {
		s.Enums = append(s.Enums, def)
	} else {
		s.Bitfields = append(s.Bitfields, def)
	}
	s.defs[def.Abbrev] = def
}

func (s *Spec) fields(xs []xField, m *Message) []*Field {
	var out []*Field
	offset := 0
	for _, xf := range xs {
		f := &Field{
			Name:        strings.TrimSpace(xf.Name),
			Abbrev:      strings.TrimSpace(xf.Abbrev),
			Type:        strings.TrimSpace(xf.Type),
			Unit:        strings.TrimSpace(xf.Unit),
			Min:         strings.TrimSpace(xf.Min),
			Max:         strings.TrimSpace(xf.Max),
			Default:     strings.TrimSpace(xf.Value),
			Fixed:       strings.EqualFold(xf.Fixed, "true"),
			MessageType: strings.TrimSpace(xf.MessageType),
			Note:        strings.TrimSpace(xf.Note),
			Description: xf.Description,
			Prefix:      strings.TrimSpace(xf.Prefix),
			Msg:         m,
			Size:        Variable,
		}
		if t := s.types[f.Type]; t != nil {
			f.Size = t.Size
		}
		switch {
		case xf.EnumDef != "":
			f.Kind = "enum"
			f.Def = s.defs[xf.EnumDef]
		case xf.BitfieldDef != "":
			f.Kind = "bitfield"
			f.Def = s.defs[xf.BitfieldDef]
		case f.Unit == "Enumerated":
			f.Kind = "enum"
		case f.Unit == "Bitfield":
			f.Kind = "bitfield"
		}
		if f.Def != nil {
			f.Values = f.Def.Values
			if f.Prefix == "" {
				f.Prefix = f.Def.Prefix
			}
		} else {
			f.Values = values(xf.Values)
		}
		f.Offset = offset
		if offset != Variable {
			if f.Size == Variable {
				offset = Variable
			} else {
				offset += f.Size
			}
		}
		out = append(out, f)
	}
	return out
}

func values(xs []xValue) []Value {
	var out []Value
	for _, v := range xs {
		id := strings.TrimSpace(v.ID)
		n, _ := strconv.ParseUint(id, 0, 64)
		out = append(out, Value{ID: id, Num: n, Name: strings.TrimSpace(v.Name),
			Abbrev: strings.TrimSpace(v.Abbrev), Description: v.Description})
	}
	return out
}

func legacyCategory(x xSpec, id int) string {
	for _, g := range x.LegacyGroups {
		lo, err1 := strconv.Atoi(g.Min)
		hi, err2 := strconv.Atoi(g.Max)
		if err1 == nil && err2 == nil && id >= lo && id <= hi {
			return g.Name
		}
	}
	if len(x.LegacyGroups) > 0 {
		return "Other"
	}
	return "Core"
}

func splitList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// Formatting helpers -----------------------------------------------------------

// Const is the constant name of an enumeration or bitfield value.
func Const(prefix, abbrev string) string {
	if prefix == "" {
		return abbrev
	}
	return prefix + "_" + abbrev
}

// Range describes the valid range of a field.
func (f *Field) Range() string {
	switch {
	case f.Min != "" && f.Max != "":
		return prettyNumber(f.Min) + " … " + prettyNumber(f.Max)
	case f.Min != "":
		return "≥ " + prettyNumber(f.Min)
	case f.Max != "":
		return "≤ " + prettyNumber(f.Max)
	}
	return ""
}

var piNames = []struct {
	v float64
	n string
}{{math.Pi, "π"}, {math.Pi / 2, "π/2"}, {2 * math.Pi, "2π"}, {math.Pi / 4, "π/4"}}

func prettyNumber(s string) string {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f == 0 {
		return s
	}
	for _, p := range piNames {
		if math.Abs(math.Abs(f)-p.v) < 1e-6 {
			if f < 0 {
				return "−" + p.n
			}
			return p.n
		}
	}
	if f < 0 {
		return "−" + strings.TrimPrefix(s, "-")
	}
	return s
}

// SizeText describes a payload size.
func (m *Message) SizeText() string {
	if !m.Variable {
		return plural(m.FixedSize, "byte")
	}
	return "≥ " + plural(m.MinSize, "byte") + ", variable"
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

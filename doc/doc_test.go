// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

package main

import (
	"os"
	"strings"
	"testing"
)

func loadSpec(t *testing.T) *Spec {
	t.Helper()
	data, err := os.ReadFile("../IMC.xml")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSizes(t *testing.T) {
	s := loadSpec(t)
	if got := s.HeaderSize(); got != 20 {
		t.Errorf("header size = %d, want 20", got)
	}
	if got := s.FooterSize(); got != 2 {
		t.Errorf("footer size = %d, want 2", got)
	}
	es := s.Message("EstimatedState")
	if es == nil || es.Variable || es.FixedSize != 88 {
		t.Errorf("EstimatedState: %+v, want a fixed payload of 88 bytes", es)
	}
	pc := s.Message("PlanControl")
	if pc == nil || !pc.Variable || pc.MinSize != 12 {
		t.Fatalf("PlanControl: want a variable payload of at least 12 bytes")
	}
	if f := pc.Fields[4]; f.Abbrev != "flags" || f.Offset != Variable {
		t.Errorf("PlanControl.flags offset = %d, want variable", f.Offset)
	}
}

func TestReferences(t *testing.T) {
	s := loadSpec(t)
	found := false
	for _, r := range s.Message("BeamConfig").EmbeddedIn {
		if r.Msg.Abbrev == "SonarData" && r.Field.Abbrev == "beam_config" {
			found = true
		}
	}
	if !found {
		t.Error("BeamConfig is not listed as carried by SonarData.beam_config")
	}
	if g := s.Group("Maneuver"); g == nil || len(g.Members) == 0 || len(g.Missing) != 0 {
		t.Errorf("Maneuver group: %+v", g)
	}
	for _, m := range s.Messages {
		for _, f := range m.Fields {
			if (f.Kind == "enum" || f.Kind == "bitfield") && len(f.Values) == 0 && f.Def == nil {
				t.Errorf("%s.%s: %s without values", m.Abbrev, f.Abbrev, f.Kind)
			}
		}
	}
}

func TestMarkup(t *testing.T) {
	r := &Markup{
		Link: func(n string) string {
			if n == "PlanSpecification" {
				return "messages/PlanSpecification.html"
			}
			return ""
		},
		Image: func(n string) string { return "images/" + n },
	}
	cases := map[string]string{
		"See :ref:`PlanSpecification`.":                         `<a class="xref" href="messages/PlanSpecification.html"><code>PlanSpecification</code></a>`,
		"Sends a PlanSpecification back.":                       `<a class="xref" href="messages/PlanSpecification.html">PlanSpecification</a>`,
		"The *op* field, a**b, 2 * 3 * 4.":                      `The <em>op</em> field, a**b, 2 * 3 * 4.`,
		"**Sidescan:**":                                         `<strong>Sidescan:</strong>`,
		"Go to https://github.com/lsts/imc.":                    `<a href="https://github.com/lsts/imc" rel="noopener">https://github.com/lsts/imc</a>.`,
		"- one\n- two\n  more":                                  `<ul><li>one</li><li>two more</li></ul>`,
		"1. a\n2. b":                                            `<ol><li>a</li><li>b</li></ol>`,
		".. figure:: ../images/x.png\n   :align: center":        `<img src="images/x.png"`,
		"+---+---+\n| a | b |\n+===+===+\n| 1 | 2 |\n+---+---+": `<thead><tr><th>a</th><th>b</th></tr></thead><tbody><tr><td>1</td><td>2</td></tr></tbody>`,
		".. code-block:: python\n   :linenos:\n\n   x = a & b":  `<pre class="code"><code>x = a &amp; b</code></pre>`,
	}
	for in, want := range cases {
		if got := string(r.Render(in)); !strings.Contains(got, want) {
			t.Errorf("Render(%q)\n got: %s\nwant: …%s…", in, got, want)
		}
	}
}

func TestSummary(t *testing.T) {
	if got := Summary("\n   Plan control request/reply. More text.\n"); got != "Plan control request/reply." {
		t.Errorf("Summary = %q", got)
	}
}

func TestVersionOrder(t *testing.T) {
	order := []string{"imc-5.2.0", "imc-5.4.0-rc1", "imc-5.4.0", "imc-5.4.2", "imc-5.4.10", "imc-5.5.4.8", "imc-5.5.11"}
	for i := 0; i+1 < len(order); i++ {
		if !versionLess(order[i], order[i+1]) || versionLess(order[i+1], order[i]) {
			t.Errorf("want %s < %s", order[i], order[i+1])
		}
	}
	if safeID("../x") || safeID("a/b") || !safeID("imc-5.4.0-rc1") {
		t.Error("safeID")
	}
}

func TestDiff(t *testing.T) {
	s := loadSpec(t)
	if c := Diff(s, s, "same"); !c.Empty() {
		t.Errorf("a version differs from itself: %+v", c)
	}
}

func TestCheck(t *testing.T) {
	if issues := Check(loadSpec(t)); len(issues) > 0 {
		t.Errorf("IMC.xml has %d issues, first: %s", len(issues), issues[0])
	}

	const bad = `<messages version="1.0">
  <types><type name="uint8_t" size="1"/><type name="message"/></types>
  <units><unit abbrev="m" name="Meter"/></units>
  <flags><flag abbrev="periodic" name="Periodic"/></flags>
  <enumerations><def name="Z" abbrev="Z" prefix="Z"><value id="0" abbrev="A" name="A"/><value id="0" abbrev="B" name="B"/></def></enumerations>
  <message-groups><message-group name="G" abbrev="G"><message-type abbrev="Ghost"/></message-group></message-groups>
  <message id="1" name="One" abbrev="One" flags="bogus">
    <field name="A" abbrev="a" type="uint8_t" unit="furlong" min="5" max="1"/>
    <field name="A again" abbrev="a" type="uint9_t"/>
    <field name="Inner" abbrev="inner" type="message" message-type="Nothing"/>
    <field name="E" abbrev="e" type="uint8_t" unit="Enumerated" enum-def="Missing"/>
  </message>
  <message id="1" name="Two" abbrev="One"/>
</messages>`
	s, err := Parse([]byte(bad))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, i := range Check(s) {
		got = append(got, i.String())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		`error: message One (1): unknown flag "bogus"`,
		`warning: message One (1) field a: unit "furlong" is not in the list of units`,
		`error: message One (1) field a: min 5 is greater than max 1`,
		`error: message One (1) field a: abbreviation used by another field`,
		`error: message One (1) field a: unknown type "uint9_t"`,
		`error: message One (1) field inner: message-type "Nothing" is neither`,
		`error: message One (1) field e: enum without values`,
		`error: message One (1): identification number already used by One`,
		`error: message One (1): abbreviation used by another message`,
		`error: enum Z: value B: id 0 already used by A`,
		`error: message group G: member Ghost is not a message`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing issue %q in:\n%s", want, all)
		}
	}
}

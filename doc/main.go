// Copyright 2025 OceanScan - Marine Systems & Technology, Lda.

// Command doc generates the IMC reference documentation from IMC.xml.
//
//	go run . [-versions] [-repo DIR] [-out DIR]
//
// The documentation of the working tree's IMC.xml goes to OUT/current. With
// -versions, every git tag is documented too, in OUT/<tag>. OUT/versions.js
// lists all the versions found in OUT for the version menu, and OUT/index.html
// redirects to the current one. Each version also has a page of changes since
// the version before it.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	repo := flag.String("repo", "..", "root of the IMC repository")
	xmlPath := flag.String("xml", "", "IMC.xml to document (default REPO/IMC.xml)")
	out := flag.String("out", "", "output folder (default REPO/doc/reference)")
	versions := flag.Bool("versions", false, "also document every git tag")
	compare := flag.String("compare", "", "tag to list changes against (default: the tag before HEAD; \"none\" to skip)")
	check := flag.Bool("check", false, "only check IMC.xml for errors the schema cannot catch, and exit")
	flag.Parse()

	if *xmlPath == "" {
		*xmlPath = filepath.Join(*repo, "IMC.xml")
	}
	if *out == "" {
		*out = filepath.Join(*repo, "doc", "reference")
	}
	if *check {
		os.Exit(runCheck(*xmlPath))
	}
	if err := run(*repo, *xmlPath, *out, *versions, *compare); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

type version struct {
	meta Meta
	xml  []byte
	spec *Spec
}

func run(repo, xmlPath, out string, all bool, compare string) error {
	data, err := os.ReadFile(xmlPath)
	if err != nil {
		return err
	}
	spec, err := Parse(data)
	if err != nil {
		return fmt.Errorf("%s: %w", xmlPath, err)
	}
	now := time.Now().UTC().Format("2006-01-02")
	cur := &version{xml: data, spec: spec, meta: Meta{
		ID: "current", Label: "Current (" + spec.Version + ")", Release: spec.Version,
		Ref: "working tree", Date: now, Generated: now,
	}}
	if c, err := git(repo, "rev-parse", "--short", "HEAD"); err == nil {
		cur.meta.Commit = c
		if st, err := git(repo, "status", "--porcelain", "--", "IMC.xml"); err == nil && st != "" {
			cur.meta.Commit += "+"
		} else if tag, err := git(repo, "describe", "--tags", "--exact-match", "HEAD"); err == nil {
			// A release: name it after its tag.
			cur.meta.Ref = tag
			cur.meta.Date, _ = git(repo, "log", "-1", "--format=%cs", "HEAD")
		}
	}

	tags := tagNames(repo)
	var older []*version // tags, newest first
	load := func(tag string) (*version, error) {
		x, err := git(repo, "show", tag+":IMC.xml")
		if err != nil {
			return nil, err
		}
		sp, err := Parse([]byte(x))
		if err != nil {
			return nil, err
		}
		date, _ := git(repo, "log", "-1", "--format=%cs", tag)
		commit, _ := git(repo, "rev-list", "-n1", "--abbrev-commit", tag)
		return &version{xml: []byte(x), spec: sp, meta: Meta{
			ID: tag, Label: "v" + sp.Version, Release: sp.Version, Ref: tag,
			Commit: commit, Date: date, Generated: now,
		}}, nil
	}

	// The version the working tree is compared with: the -compare tag, else the
	// nearest tag HEAD descends from (before HEAD's own tag, for a release),
	// else the newest tag.
	base := compare
	if base == "" {
		from := "HEAD"
		if cur.meta.Ref != "working tree" {
			from = "HEAD^"
		}
		if t, err := git(repo, "describe", "--tags", "--abbrev=0", from); err == nil {
			base = t
		} else if len(tags) > 0 {
			base = tags[0]
		}
	}

	switch {
	case all:
		for _, t := range tags {
			v, err := load(t)
			if err != nil {
				fmt.Fprintf(os.Stderr, "warning: skipping %s: %v\n", t, err)
				continue
			}
			older = append(older, v)
		}
	case base != "none" && base != "":
		v, err := load(base)
		if err != nil {
			return fmt.Errorf("loading %s: %w", base, err)
		}
		older = append(older, v)
	}

	build := func(v *version, prev *version) error {
		if !safeID(v.meta.ID) {
			return fmt.Errorf("refusing to write a version named %q", v.meta.ID)
		}
		var ch *Changes
		if prev != nil {
			ch = Diff(prev.spec, v.spec, prev.meta.Ref)
		}
		n, err := Build(v.spec, v.meta, ch, v.xml, filepath.Join(out, v.meta.ID))
		if err != nil {
			return fmt.Errorf("%s: %w", v.meta.ID, err)
		}
		fmt.Printf("* %-16s IMC %-10s %4d messages, %4d files\n", v.meta.ID, v.spec.Version, len(v.spec.Messages), n)
		return nil
	}

	var prev *version
	for _, v := range older {
		if v.meta.ID == base {
			prev = v
		}
	}
	if err := build(cur, prev); err != nil {
		return err
	}
	if all {
		for k, v := range older {
			var p *version
			if k+1 < len(older) {
				p = older[k+1]
			}
			if err := build(v, p); err != nil {
				return err
			}
		}
	}
	return writeIndex(out)
}

// writeIndex lists the versions found in out and redirects to the current one.
func writeIndex(out string) error {
	type entry struct {
		Meta
		Categories []string `json:"categories"`
		Messages   []string `json:"messages"`
	}
	var list []entry
	dirs, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, d := range dirs {
		data, err := os.ReadFile(filepath.Join(out, d.Name(), "version.json"))
		if err != nil || !d.IsDir() {
			continue // not a version, or documentation from the old generator
		}
		var e entry
		if json.Unmarshal(data, &e) == nil && e.ID == d.Name() {
			list = append(list, e)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if (list[i].ID == "current") != (list[j].ID == "current") {
			return list[i].ID == "current"
		}
		return versionLess(list[j].Release, list[i].Release)
	})
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "versions.js"), []byte("window.IMC_VERSIONS="+string(data)+";\n"), 0o644); err != nil {
		return err
	}
	target := "current/index.html"
	if len(list) > 0 {
		target = list[0].ID + "/index.html"
	}
	page := `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>IMC documentation</title>` +
		`<meta http-equiv="refresh" content="0; url=` + target + `"></head>` +
		`<body><p>Redirecting to <a href="` + target + `">the IMC documentation</a>.</p></body></html>`
	return os.WriteFile(filepath.Join(out, "index.html"), []byte(page), 0o644)
}

func git(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err
}

// tagNames returns the git tags, newest version first.
func tagNames(repo string) []string {
	s, err := git(repo, "tag", "--list")
	if err != nil || s == "" {
		return nil
	}
	tags := strings.Fields(s)
	sort.SliceStable(tags, func(i, j int) bool { return versionLess(tags[j], tags[i]) })
	return tags
}

var numRe = regexp.MustCompile(`\d+`)

// versionLess orders versions such as 5.4.0-rc1 < 5.4.0 < 5.4.10 < 5.5.4.8.
func versionLess(a, b string) bool {
	na, pa := splitVersion(a)
	nb, pb := splitVersion(b)
	for k := 0; k < len(na) || k < len(nb); k++ {
		x, y := 0, 0
		if k < len(na) {
			x = na[k]
		}
		if k < len(nb) {
			y = nb[k]
		}
		if x != y {
			return x < y
		}
	}
	// A pre-release comes before its release.
	if (pa == "") != (pb == "") {
		return pa != ""
	}
	return pa < pb
}

func splitVersion(v string) ([]int, string) {
	v = strings.TrimLeft(v, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-_v")
	pre := ""
	if k := strings.Index(v, "-"); k >= 0 {
		v, pre = v[:k], v[k+1:]
	}
	var nums []int
	for _, p := range numRe.FindAllString(v, -1) {
		n, _ := strconv.Atoi(p)
		nums = append(nums, n)
	}
	return nums, pre
}

var safeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func safeID(id string) bool { return safeRe.MatchString(id) && !strings.Contains(id, "..") }

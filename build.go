package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Builder turns site.yaml plus the theme into a static site.
type Builder struct {
	ConfigPath string
	OutDir     string
	ThemeDir   string
	IconDir    string
	StaticDir  string
	Dev        bool   // adds the live-reload script
	SiteURL    string // overrides site.url, for builds that learn the address late
	Card       bool   // also writes card.html, the link preview image as a page
}

// Result reports what a build did.
type Result struct {
	Out      string
	Sections int
	Icons    int
	Bytes    int
	Missing  []string // icons named in the YAML with no file
	Took     time.Duration
}

func (r *Result) Print(w io.Writer) {
	fmt.Fprintf(w, "built %s/index.html: %d sections, %d icons, %.1f kB, %s\n",
		r.Out, r.Sections, r.Icons, float64(r.Bytes)/1000, r.Took.Round(time.Millisecond))
	if len(r.Missing) > 0 {
		fmt.Fprintf(w, "missing icons (shown as initials): %s\n  run `go run . icons` to download them, or add SVG files to icons/custom/\n",
			strings.Join(r.Missing, ", "))
	}
}

// page is what the templates see.
type page struct {
	*Config
	Dev      bool
	Version  string
	Year     int
	Vars     template.CSS
	Palette  template.JS
	JSONLD   template.JS
	Nav      []Section
	HasPhoto bool
	ImageURL string // site.image as an absolute address, when site.url is known
}

func (b *Builder) Build() (*Result, error) {
	start := time.Now()
	cfg, err := LoadConfig(b.ConfigPath)
	if err != nil {
		return nil, err
	}
	if b.SiteURL != "" {
		cfg.Site.URL = b.SiteURL
	}
	if cfg.Site.URL != "" {
		cfg.Site.URL = strings.TrimRight(cfg.Site.URL, "/") + "/"
	}
	r := &renderer{b: b, cfg: cfg, icons: map[string]*iconDef{}, missing: map[string]bool{}}
	tpl, err := template.New("site").Funcs(r.funcs()).ParseGlob(filepath.Join(b.ThemeDir, "templates", "*.tmpl"))
	if err != nil {
		return nil, err
	}
	r.tpl = tpl

	if err := os.MkdirAll(b.OutDir, 0o755); err != nil {
		return nil, err
	}
	version, err := b.copyAssets()
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(b.OutDir, "favicon.svg"), favicon(cfg), 0o644); err != nil {
		return nil, err
	}

	p := &page{
		Config:  cfg,
		Dev:     b.Dev,
		Version: version,
		Year:    time.Now().Year(),
		Vars:    themeVars(cfg.Theme),
		Palette: r.palette(),
		JSONLD:  jsonLD(cfg),
	}
	if img := cfg.Site.Image; img != "" {
		p.ImageURL = img
		if !isExternal(img) {
			p.ImageURL = cfg.Site.URL + strings.TrimLeft(img, "/")
		}
	}
	for _, s := range cfg.Sections {
		if s.NavTitle() != "" {
			p.Nav = append(p.Nav, s)
		}
	}

	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, "page", p); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(b.OutDir, "index.html"), buf.Bytes(), 0o644); err != nil {
		return nil, err
	}

	if b.Card {
		var card bytes.Buffer
		if err := tpl.ExecuteTemplate(&card, "card", p); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(b.OutDir, "card.html"), card.Bytes(), 0o644); err != nil {
			return nil, err
		}
	}

	res := &Result{Out: b.OutDir, Sections: len(cfg.Sections), Icons: len(r.icons), Bytes: buf.Len(), Took: time.Since(start)}
	for m := range r.missing {
		res.Missing = append(res.Missing, m)
	}
	sort.Strings(res.Missing)
	return res, nil
}

// copyAssets copies theme/assets to dist/assets and static/ to dist/, and
// returns a short hash of the theme files for cache busting.
func (b *Builder) copyAssets() (string, error) {
	h := sha1.New()
	copyTree := func(src, dst string, hash bool) error {
		if _, err := os.Stat(src); os.IsNotExist(err) {
			return nil
		}
		return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(src, p)
			target := filepath.Join(dst, rel)
			if d.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if hash {
				h.Write(data)
			}
			return os.WriteFile(target, data, 0o644)
		})
	}
	if err := copyTree(filepath.Join(b.ThemeDir, "assets"), filepath.Join(b.OutDir, "assets"), true); err != nil {
		return "", err
	}
	if err := copyTree(b.StaticDir, b.OutDir, false); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:8], nil
}

// ---------------------------------------------------------------- rendering

type renderer struct {
	b       *Builder
	cfg     *Config
	tpl     *template.Template
	icons   map[string]*iconDef // by sprite id
	order   []string
	missing map[string]bool
}

type iconDef struct {
	id, viewBox, body string
	stroke            bool
}

func (r *renderer) funcs() template.FuncMap {
	return template.FuncMap{
		"icon":     r.icon,
		"iconOr":   r.iconOr,
		"chipIcon": r.chipIcon,
		"need":     r.need,
		"sprite":   r.sprite,
		"section":  r.section,
		"md":       md,
		"status":   statusClass,
		"host":     displayHost,
		"external": isExternal,
		"lines":    func(s string) []string { return strings.Split(strings.TrimRight(s, "\n"), "\n") },
		"termOut":  termOut,
		"pad":      func(i int) string { return fmt.Sprintf("%02d", i) },
		"join":     strings.Join,
		"lower":    strings.ToLower,
		"initials": initials,
		"number":   isNumber,
		"isLast":   func(i, n int) bool { return i == n-1 },
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
	}
}

// section runs the template that belongs to the section's type.
func (r *renderer) section(s Section) (template.HTML, error) {
	name := "section-" + s.Type
	if r.tpl.Lookup(name) == nil {
		var have []string
		for _, t := range r.tpl.Templates() {
			if strings.HasPrefix(t.Name(), "section-") {
				have = append(have, strings.TrimPrefix(t.Name(), "section-"))
			}
		}
		sort.Strings(have)
		return "", fmt.Errorf("section %q: unknown type %q (available: %s)", s.ID, s.Type, strings.Join(have, ", "))
	}
	var buf bytes.Buffer
	if err := r.tpl.ExecuteTemplate(&buf, name, s); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}

var (
	svgRe     = regexp.MustCompile(`(?s)<svg\b([^>]*)>(.*)</svg>`)
	viewBoxRe = regexp.MustCompile(`viewBox="([^"]+)"`)
	sizeRe    = regexp.MustCompile(`\b(width|height)="([0-9.]+)`)
	junkRe    = regexp.MustCompile(`(?s)<title>.*?</title>|<desc>.*?</desc>|<!--.*?-->|<style.*?</style>|<script.*?</script>|\sclass="[^"]*"`)
	idCleanRe = regexp.MustCompile(`[^a-z0-9]+`)
)

// load finds an icon file. A name may carry a folder prefix ("ui:star");
// without one the folders are searched in the order custom, brand, ui.
func (r *renderer) load(name string) *iconDef {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return nil
	}
	dirs := []string{"custom", "brand", "ui"}
	if d, n, ok := strings.Cut(name, ":"); ok {
		dirs, name = []string{d}, n
	}
	for _, d := range dirs {
		id := "i-" + idCleanRe.ReplaceAllString(d+"-"+name, "-")
		if def, ok := r.icons[id]; ok {
			return def
		}
		raw, err := os.ReadFile(filepath.Join(r.b.IconDir, d, name+".svg"))
		if err != nil {
			continue
		}
		m := svgRe.FindSubmatch(raw)
		if m == nil {
			continue
		}
		attrs, body := string(m[1]), string(m[2])
		def := &iconDef{id: id, viewBox: "0 0 24 24", stroke: strings.Contains(attrs, `stroke="currentColor"`)}
		if vb := viewBoxRe.FindStringSubmatch(attrs); vb != nil {
			def.viewBox = vb[1]
		} else if sz := sizeRe.FindAllStringSubmatch(attrs, 2); len(sz) == 2 {
			def.viewBox = "0 0 " + sz[0][2] + " " + sz[1][2]
		}
		def.body = strings.Join(strings.Fields(junkRe.ReplaceAllString(body, "")), " ")
		r.icons[id] = def
		r.order = append(r.order, id)
		return def
	}
	r.missing[name] = true
	return nil
}

// icon draws an icon by name, or nothing when the name is empty or unknown.
func (r *renderer) icon(name string, class ...string) template.HTML {
	cls := "ic"
	if len(class) > 0 {
		cls += " " + class[0]
	}
	// "text:VM" draws the letters themselves, for names that have no logo.
	if t, ok := strings.CutPrefix(strings.TrimSpace(name), "text:"); ok {
		return template.HTML(fmt.Sprintf(`<span class="%s mono-ic" aria-hidden="true">%s</span>`, html.EscapeString(cls), html.EscapeString(t)))
	}
	def := r.load(name)
	if def == nil {
		return ""
	}
	return template.HTML(fmt.Sprintf(`<svg class="%s" aria-hidden="true"><use href="#%s"/></svg>`, html.EscapeString(cls), def.id))
}

// iconOr draws the icon, or a small square with initials when there is none.
func (r *renderer) iconOr(name, label string, class ...string) template.HTML {
	if out := r.icon(name, class...); out != "" {
		return out
	}
	cls := "ic mono-ic"
	if len(class) > 0 {
		cls += " " + class[0]
	}
	return template.HTML(fmt.Sprintf(`<span class="%s" aria-hidden="true">%s</span>`, html.EscapeString(cls), html.EscapeString(initials(label))))
}

// chipIcon returns the icon name of a chip: its own, or the tech map's.
func (r *renderer) chipIcon(c Chip) string {
	if c.Icon != "" {
		return c.Icon
	}
	for k, v := range r.cfg.Tech {
		if strings.EqualFold(k, c.Name) {
			return v
		}
	}
	return ""
}

// need registers icons that only the script uses, so they land in the sprite.
func (r *renderer) need(names ...string) string {
	for _, n := range names {
		r.load(n)
	}
	return ""
}

// sprite writes every icon used so far as an SVG symbol. Call it last.
func (r *renderer) sprite() template.HTML {
	var b strings.Builder
	b.WriteString(`<svg class="sprite" aria-hidden="true" width="0" height="0">`)
	for _, id := range r.order {
		d := r.icons[id]
		g := `<g fill="currentColor">`
		if d.stroke {
			g = `<g fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">`
		}
		fmt.Fprintf(&b, `<symbol id="%s" viewBox="%s">%s%s</g></symbol>`, d.id, html.EscapeString(d.viewBox), g, d.body)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}

// palette lists what the command palette offers, as JSON.
func (r *renderer) palette() template.JS {
	type entry struct {
		Group string `json:"g"`
		Label string `json:"l"`
		Hint  string `json:"h,omitempty"`
		Href  string `json:"u,omitempty"`
		Act   string `json:"a,omitempty"`
		Copy  string `json:"c,omitempty"`
		Icon  string `json:"i,omitempty"`
	}
	id := func(name, fallback string) string {
		if d := r.load(name); d != nil {
			return d.id
		}
		delete(r.missing, strings.ToLower(name))
		if d := r.load(fallback); d != nil {
			return d.id
		}
		return ""
	}
	var out []entry
	out = append(out, entry{Group: "Go to", Label: "Top", Href: "#top", Icon: id("ui:arrow-up", "")})
	for _, s := range r.cfg.Sections {
		if s.NavTitle() == "" {
			continue
		}
		out = append(out, entry{Group: "Go to", Label: s.NavTitle(), Href: "#" + s.ID, Icon: id(s.Icon, "ui:corner-down-left")})
	}
	seen := map[string]bool{}
	addLink := func(l Link) {
		if l.URL == "" || strings.HasPrefix(l.URL, "#") || seen[l.URL] {
			return
		}
		seen[l.URL] = true
		e := entry{Group: "Links", Label: l.Label, Hint: displayHost(l.URL), Href: l.URL, Icon: id(l.Icon, "ui:external-link")}
		if strings.HasPrefix(l.URL, "mailto:") {
			e.Group, e.Label, e.Href, e.Copy = "Actions", "Copy email address", "", strings.TrimPrefix(l.URL, "mailto:")
			e.Icon = id("ui:copy", "")
		}
		out = append(out, e)
	}
	for _, l := range r.cfg.Hero.Buttons {
		addLink(l)
	}
	for _, l := range r.cfg.Hero.Socials {
		addLink(l)
	}
	for _, s := range r.cfg.Sections {
		if s.Email != "" {
			addLink(Link{Label: "Email", URL: "mailto:" + s.Email})
		}
		for _, l := range s.Links {
			addLink(l)
		}
		for _, it := range s.Items {
			if it.Repo != "" {
				addLink(Link{Label: it.Repo, URL: "https://github.com/" + it.Repo, Icon: "github"})
			}
		}
	}
	out = append(out, entry{Group: "Actions", Label: "Switch between dark and light", Act: "theme", Icon: id("ui:moon", "")})
	j, _ := json.Marshal(out)
	return template.JS(j)
}

// ------------------------------------------------------------------ helpers

var (
	mdCode   = regexp.MustCompile("`([^`]+)`")
	mdBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalic = regexp.MustCompile(`\*([^*]+)\*`)
	mdLink   = regexp.MustCompile(`\[([^\]]+)\]\(((?:https?://|mailto:|#|/)[^)\s]*)\)`)
)

// md renders the small inline subset allowed in text fields:
// **bold**, *italic*, `code` and [label](url).
func md(s string) template.HTML {
	s = html.EscapeString(strings.TrimSpace(s))
	s = mdCode.ReplaceAllString(s, "<code>$1</code>")
	s = mdBold.ReplaceAllString(s, "<strong>$1</strong>")
	s = mdItalic.ReplaceAllString(s, "<em>$1</em>")
	s = mdLink.ReplaceAllStringFunc(s, func(m string) string {
		p := mdLink.FindStringSubmatch(m)
		attr := ""
		if isExternal(html.UnescapeString(p[2])) {
			attr = ` target="_blank" rel="noopener"`
		}
		return fmt.Sprintf(`<a href="%s"%s>%s</a>`, p[2], attr, p[1])
	})
	return template.HTML(s)
}

var termGood = regexp.MustCompile(`\b(Running|Ready|True|Active|Bound|Healthy|Succeeded|Available)\b`)

// termOut escapes a line of terminal output and marks the status words.
func termOut(line string) template.HTML {
	s := html.EscapeString(line)
	return template.HTML(termGood.ReplaceAllString(s, `<span class="ok">$1</span>`))
}

func statusClass(s string) string {
	switch strings.ToLower(s) {
	case "running", "active", "open", "current", "maintained":
		return "live"
	case "":
		return ""
	default:
		return "done"
	}
}

func isExternal(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")
}

func displayHost(u string) string {
	if strings.HasPrefix(u, "mailto:") {
		return strings.TrimPrefix(u, "mailto:")
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" {
		return u
	}
	return strings.TrimSuffix(strings.TrimPrefix(p.Host, "www.")+p.Path, "/")
}

func initials(s string) string {
	var out []rune
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '-' || r == '_' || r == '/' || r == ':' }) {
		rs := []rune(w)
		out = append(out, rs[0])
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 1 {
		if rs := []rune(s); len(rs) > 1 {
			out = append(out, rs[1])
		}
	}
	return strings.ToUpper(string(out[:1])) + strings.ToLower(string(out[1:]))
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// The page backgrounds accent text has to stay readable on.
const (
	darkBg  = "#08090b"
	lightBg = "#f7f7f4"
)

// themeVars turns the theme block into CSS custom properties.
func themeVars(t Theme) template.CSS {
	return template.CSS(fmt.Sprintf(
		":root{--accent-dark:%s;--accent-dark-ink:%s;--accent-dark-text:%s;--accent-light:%s;--accent-light-ink:%s;--accent-light-text:%s;--tint:%s;--radius:%dpx;--width:%dpx}",
		t.Accent.Dark, inkOn(t.Accent.Dark), readable(t.Accent.Dark, darkBg, 6),
		t.Accent.Light, inkOn(t.Accent.Light), readable(t.Accent.Light, lightBg, 4.5),
		strconv.FormatFloat(float64(t.Tint)/100, 'f', -1, 64), t.Radius, t.Width))
}

type rgb [3]float64

func parseHex(hex string) rgb {
	var c rgb
	for i := 0; i < 3; i++ {
		v, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		c[i] = float64(v) / 255
	}
	return c
}

func (c rgb) hex() string {
	return fmt.Sprintf("#%02x%02x%02x", int(math.Round(c[0]*255)), int(math.Round(c[1]*255)), int(math.Round(c[2]*255)))
}

// luminance is the WCAG relative luminance.
func (c rgb) luminance() float64 {
	var l [3]float64
	for i, f := range c {
		if f <= 0.03928 {
			l[i] = f / 12.92
		} else {
			l[i] = math.Pow((f+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

func contrast(a, b rgb) float64 {
	la, lb := a.luminance(), b.luminance()
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// inkOn picks black or white text for a background colour.
func inkOn(hex string) string {
	if parseHex(hex).luminance() > 0.3 {
		return "#08090b"
	}
	return "#ffffff"
}

// readable returns the colour to use for text and icons on bg: the colour
// itself when it already reaches the contrast ratio, otherwise the nearest
// lighter (on a dark page) or darker (on a light page) shade that does.
func readable(hex, bg string, ratio float64) string {
	c, back := parseHex(hex), parseHex(bg)
	to := rgb{1, 1, 1}
	if back.luminance() > 0.5 {
		to = rgb{0, 0, 0}
	}
	for step := 0; step <= 50; step++ {
		t := float64(step) / 50
		m := rgb{c[0] + (to[0]-c[0])*t, c[1] + (to[1]-c[1])*t, c[2] + (to[2]-c[2])*t}
		if contrast(m, back) >= ratio {
			if step == 0 {
				return hex
			}
			return m.hex()
		}
	}
	return to.hex()
}

// favicon draws the header mark as the site icon.
func favicon(c *Config) []byte {
	mark := c.Header.Mark
	if mark == "" {
		mark = initials(c.Site.Author)
	}
	return []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="15" fill="%s"/><text x="32" y="43" text-anchor="middle" font-family="ui-monospace,Menlo,Consolas,monospace" font-size="30" font-weight="700" fill="%s">%s</text></svg>`,
		c.Theme.Accent.Dark, inkOn(c.Theme.Accent.Dark), html.EscapeString(mark)))
}

// jsonLD describes the person for search engines.
func jsonLD(c *Config) template.JS {
	p := map[string]any{
		"@context": "https://schema.org",
		"@type":    "Person",
		"name":     c.Site.Author,
	}
	if c.Site.JobTitle != "" {
		p["jobTitle"] = c.Site.JobTitle
	} else if c.Hero.Role != "" {
		p["jobTitle"] = c.Hero.Role
	}
	if c.Site.URL != "" {
		p["url"] = c.Site.URL
	}
	if c.Hero.Location != "" {
		p["address"] = map[string]string{"@type": "PostalAddress", "addressLocality": c.Hero.Location}
	}
	var same []string
	for _, l := range c.Hero.Socials {
		if isExternal(l.URL) {
			same = append(same, l.URL)
		}
	}
	if len(same) > 0 {
		p["sameAs"] = same
	}
	j, _ := json.Marshal(p)
	return template.JS(j)
}

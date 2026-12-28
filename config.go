package main

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config is the whole site. Every field maps to a key in site.yaml.
type Config struct {
	Site     Site              `yaml:"site"`
	Theme    Theme             `yaml:"theme"`
	Tech     map[string]string `yaml:"tech"` // display name -> icon name, used by every chip
	Header   Header            `yaml:"header"`
	Hero     Hero              `yaml:"hero"`
	Sections []Section         `yaml:"sections"`
	Footer   Footer            `yaml:"footer"`
}

type Site struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	URL         string `yaml:"url"`
	Language    string `yaml:"language"`
	Author      string `yaml:"author"`
	JobTitle    string `yaml:"job_title"`
	Image       string `yaml:"image"` // social preview image, relative to the site root
}

type Theme struct {
	Mode       string `yaml:"mode"`       // dark, light or auto
	Accent     Accent `yaml:"accent"`     // one colour per mode
	Tint       int    `yaml:"tint"`       // 0-30: how much of the accent colours the backgrounds
	Radius     int    `yaml:"radius"`     // corner radius of cards, in px
	Background string `yaml:"background"` // packets, grid or none
	Width      int    `yaml:"width"`      // content width, in px
}

type Accent struct {
	Dark  string `yaml:"dark"`
	Light string `yaml:"light"`
}

type Header struct {
	Mark    string `yaml:"mark"`    // one or two letters in the logo square
	Brand   string `yaml:"brand"`   // text beside it
	CTA     *Link  `yaml:"cta"`     // button on the right
	Palette *bool  `yaml:"palette"` // command palette (Ctrl+K), on by default
}

type Link struct {
	Label    string `yaml:"label"`
	URL      string `yaml:"url"`
	Icon     string `yaml:"icon"`
	Style    string `yaml:"style"`    // primary or ghost
	Download bool   `yaml:"download"` // adds the download attribute
	Copy     bool   `yaml:"copy"`     // copies the address instead of opening it (mailto links)
}

type Hero struct {
	Status   string     `yaml:"status"`
	Location string     `yaml:"location"`
	Timezone string     `yaml:"timezone"` // IANA name; shows a live local clock
	Name     StringList `yaml:"name"`     // one entry per line
	Role     string     `yaml:"role"`
	Text     string     `yaml:"text"`
	Buttons  []Link     `yaml:"buttons"`
	Socials  []Link     `yaml:"socials"`
	Stack    []Chip     `yaml:"stack"`
	Terminal *Terminal  `yaml:"terminal"`
	Photo    string     `yaml:"photo"` // shown in place of the terminal when set
}

type Terminal struct {
	Title string `yaml:"title"`
	Steps []Step `yaml:"steps"`
}

type Step struct {
	Cmd string `yaml:"cmd"`
	Out string `yaml:"out"`
}

// Section is one block of the page. Type selects the template
// theme/templates/section-<type>.tmpl; the other fields are the data
// that template reads. Unused fields stay empty.
type Section struct {
	Type   string   `yaml:"type"`
	ID     string   `yaml:"id"`
	Title  string   `yaml:"title"`
	Label  string   `yaml:"label"`  // small line above the title
	Intro  string   `yaml:"intro"`  // paragraph under the title
	Nav    string   `yaml:"nav"`    // menu label; "-" keeps it out of the menu
	Icon   string   `yaml:"icon"`   // icon in the command palette
	Layout string   `yaml:"layout"` // meaning depends on the type
	Items  []Item   `yaml:"items"`
	Groups []Group  `yaml:"groups"`
	Body   []string `yaml:"body"`
	More   *Link    `yaml:"more"`

	// repos
	GitHubStars    bool `yaml:"github_stars"`     // read star counts from the GitHub API in the browser
	HideStarsBelow int  `yaml:"hide_stars_below"` // keep small counts hidden

	// contact
	Email string `yaml:"email"`
	Links []Link `yaml:"links"`
	Facts []Fact `yaml:"facts"`

	Index int `yaml:"-"`
}

type Item struct {
	Title     string   `yaml:"title"`
	Subtitle  string   `yaml:"subtitle"`
	Tag       string   `yaml:"tag"`
	Summary   string   `yaml:"summary"`
	Icon      string   `yaml:"icon"`
	URL       string   `yaml:"url"`
	Period    string   `yaml:"period"`
	Date      string   `yaml:"date"`
	Org       string   `yaml:"org"`
	OrgURL    string   `yaml:"org_url"`
	Location  string   `yaml:"location"`
	Status    string   `yaml:"status"` // running, active, completed, archived, or any word
	Badge     string   `yaml:"badge"`
	Role      string   `yaml:"role"`
	Repo      string   `yaml:"repo"` // owner/name on GitHub
	Note      string   `yaml:"note"`
	Flow      []string `yaml:"flow"` // icons drawn as a connected chain on a card
	Body      []string `yaml:"body"`
	Bullets   []string `yaml:"bullets"`
	Stack     []Chip   `yaml:"stack"`
	Links     []Link   `yaml:"links"`
	Open      bool     `yaml:"open"`
	Highlight bool     `yaml:"highlight"` // draws the badge in the accent colour

	// stats
	Value  string `yaml:"value"`
	Prefix string `yaml:"prefix"`
	Suffix string `yaml:"suffix"`
	Label  string `yaml:"label"`
}

type Group struct {
	Title string `yaml:"title"`
	Icon  string `yaml:"icon"`
	Text  string `yaml:"text"`
	Span  int    `yaml:"span"` // columns out of 6 in the grid layout
	Items []Chip `yaml:"items"`
	Link  *Link  `yaml:"link"`
}

type Fact struct {
	Label string `yaml:"label"`
	Value string `yaml:"value"`
	Icon  string `yaml:"icon"`
}

type Footer struct {
	Text  string `yaml:"text"`
	Note  string `yaml:"note"`
	Links []Link `yaml:"links"`
}

// Chip is a small label with an optional icon. In YAML it is either a
// plain string ("Kubernetes") or a map ({name: Kubernetes, icon: kubernetes, url: ...}).
// A plain string gets its icon from the top-level tech map.
type Chip struct {
	Name string `yaml:"name"`
	Icon string `yaml:"icon"`
	URL  string `yaml:"url"`
}

func (c *Chip) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		c.Name = n.Value
		return nil
	}
	type plain Chip
	return n.Decode((*plain)(c))
}

// StringList accepts one string or a list of strings.
type StringList []string

func (s *StringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*s = []string{n.Value}
		return nil
	}
	var l []string
	if err := n.Decode(&l); err != nil {
		return err
	}
	*s = l
	return nil
}

var (
	idRe    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// LoadConfig reads and checks site.yaml. Unknown keys are errors, so a
// typo is reported with its line number.
func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	c.defaults()
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

func (c *Config) defaults() {
	if c.Site.Language == "" {
		c.Site.Language = "en"
	}
	if c.Site.Author == "" {
		c.Site.Author = strings.Join(c.Hero.Name, " ")
	}
	if c.Site.Title == "" {
		c.Site.Title = c.Site.Author
	}
	if c.Theme.Mode == "" {
		c.Theme.Mode = "auto"
	}
	if c.Theme.Accent.Dark == "" {
		c.Theme.Accent.Dark = "#3ecf8e"
	}
	if c.Theme.Accent.Light == "" {
		c.Theme.Accent.Light = "#0b7a4b"
	}
	if c.Theme.Radius == 0 {
		c.Theme.Radius = 16
	}
	if c.Theme.Width == 0 {
		c.Theme.Width = 1180
	}
	if c.Theme.Background == "" {
		c.Theme.Background = "packets"
	}
	if c.Header.Brand == "" {
		c.Header.Brand = c.Site.Author
	}
	for i := range c.Sections {
		c.Sections[i].Index = i + 1
	}
}

func (c *Config) validate() error {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }

	if len(c.Hero.Name) == 0 {
		add("hero.name is required")
	}
	switch c.Theme.Mode {
	case "dark", "light", "auto":
	default:
		add("theme.mode must be dark, light or auto, not %q", c.Theme.Mode)
	}
	switch c.Theme.Background {
	case "packets", "grid", "none":
	default:
		add("theme.background must be packets, grid or none, not %q", c.Theme.Background)
	}
	if c.Theme.Tint < 0 || c.Theme.Tint > 30 {
		add("theme.tint must be between 0 and 30, not %d", c.Theme.Tint)
	}
	for name, v := range map[string]string{"theme.accent.dark": c.Theme.Accent.Dark, "theme.accent.light": c.Theme.Accent.Light} {
		if !colorRe.MatchString(v) {
			add("%s must be a colour like \"#3ecf8e\", not %q", name, v)
		}
	}
	seen := map[string]bool{}
	for i, s := range c.Sections {
		where := fmt.Sprintf("sections[%d]", i)
		if s.Type == "" {
			add("%s: type is required", where)
		}
		if !idRe.MatchString(s.ID) {
			add("%s: id %q must be lowercase letters, digits and dashes", where, s.ID)
		}
		if seen[s.ID] {
			add("%s: id %q is used twice", where, s.ID)
		}
		seen[s.ID] = true
		for j, it := range s.Items {
			if it.Repo != "" && strings.Count(it.Repo, "/") != 1 {
				add("%s.items[%d]: repo %q must look like owner/name", where, j, it.Repo)
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("\n  - %s", strings.Join(errs, "\n  - "))
	}
	return nil
}

// NavTitle is the label a section gets in the menu.
func (s Section) NavTitle() string {
	if s.Nav == "-" {
		return ""
	}
	if s.Nav != "" {
		return s.Nav
	}
	return s.Title
}

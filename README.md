# portfolio

My personal site. All content lives in `site.yaml`; a small Go program renders it to static HTML.

![Preview](docs/preview-dark.png)

## Use

```
go run . serve     # preview on http://localhost:8080, reloads when a file changes
go run . build     # write the site to ./dist
go run . icons     # download icons named in site.yaml but missing from ./icons
go run . card      # also write dist/card.html, the link preview image as a page
```

Needs Go 1.22 or newer. The output in `dist/` is plain files and can be hosted anywhere.

## Publishing

`.github/workflows/pages.yml` publishes the site to GitHub Pages on a push to `main`.
Set Pages > Source to "GitHub Actions" in the repository settings first. The workflow
passes the site's address to the build (`-url`), so `site.url` can stay empty; set it
when hosting somewhere else.

`static/og.png` is the image shown when the link is shared. After changing the name,
role, colours or terminal, run `go run . card`, open `dist/card.html` at 1200 x 630
and save a screenshot over `static/og.png`.

## Editing

Everything is in `site.yaml`:

| Key | What it sets |
|---|---|
| `site` | page title, description, public URL, social preview image |
| `theme` | dark, light or auto; accent colour per mode; `tint` (0-30, how much of the accent colours the backgrounds); corner radius; width; background animation |
| `tech` | which icon a technology name gets, everywhere on the site |
| `header` | logo letters, name, button |
| `hero` | status line, location and clock, name, role, intro, buttons, social links, icon strip, terminal |
| `sections` | the page, top to bottom |
| `footer` | closing line and links |

Unknown keys are errors, so a typo is reported with its line number.

### Section types

| `type` | Shows | Main fields |
|---|---|---|
| `stats` | large numbers that count up | `items[]`: `value`, `suffix`, `label`, `icon` |
| `cards` | project cards that open a dialog | `items[]`: `tag`, `title`, `summary`, `flow`, `body`, `bullets`, `stack`, `links` |
| `repos` | GitHub repositories, optional live star counts | `github_stars`, `hide_stars_below`, `items[]`: `repo`, `title`, `summary`, `role`, `period`, `status`, `stack` |
| `skills` | groups of chips | `layout: grid` or `tabs`, `groups[]`: `title`, `icon`, `text`, `span`, `items` |
| `timeline` | jobs that expand | `items[]`: `period`, `title`, `org`, `org_url`, `location`, `status`, `open`, `bullets`, `stack` |
| `education` | schools | `items[]`: `period`, `title`, `subtitle`, `summary`, `note` |
| `list` | rows, or cards with `layout: grid` | `items[]`: `date`, `badge`, `highlight`, `title`, `org`, `icon`, `url` |
| `text` | paragraphs | `body[]` |
| `contact` | closing panel | `title`, `intro`, `email`, `links`, `facts` |

Every section also takes `id`, `title`, `label`, `intro`, `nav` (menu label, `"-"` to hide) and `icon`.
To add a type, define a template named `section-<type>` in `theme/templates/`.

### Icons

An icon is the name of an SVG file in `icons/`, searched in the order `custom/`, `brand/`, `ui/`.
A prefix picks the folder (`ui:star`), and `text:VM` draws letters in place of a logo.
`go run . icons` fetches missing names from Simple Icons, then Lucide. Your own SVGs go in `icons/custom/`.

### Text

Text fields accept `**bold**`, `*italic*`, `` `code` `` and `[label](https://link)`.

### Files

Anything in `static/` is copied to the site root (`cv.pdf`, a photo, a preview image).

## Layout

```
site.yaml          content
main.go            commands
config.go          the YAML schema and its checks
build.go           rendering, icons, helpers
serve.go           preview server with live reload, icon download
theme/templates    HTML templates, one per section type
theme/assets       styles.css, site.js, fonts
icons/             brand/ (Simple Icons, CC0), ui/ (Lucide, ISC), custom/
static/            files copied as they are
```

Fonts are Geist and Geist Mono (SIL Open Font License, `theme/assets/fonts/OFL.txt`).
The licences of the icon sets are in `icons/brand/LICENSE.md` and `icons/ui/LICENSE`.
Brand logos belong to their owners.

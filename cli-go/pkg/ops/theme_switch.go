package ops

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/bundle"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
	"github.com/vdibart/polis-cli/cli-go/pkg/theme"
)

// ⭐⭐ SWITCHING THE SITE'S THEME HAS ONE IMPLEMENTATION.
//
// /v1/site/theme (the v5 app's enhance section, and MCP's site_set_theme,
// generated from it) and polis site set theme both call SetTheme. The checks
// are every caller's, made before anything changes: a reserved theme is
// refused, a theme the site does not have is refused, and a theme the site's
// shape cannot draw is refused, each naming the themes that may be chosen.
// A host supplies only its renderer and where its event goes.

// ErrThemeRefused is a theme switch refused before anything changed:
// errors.Is(err, ErrThemeRefused), with the message the caller shows.
var ErrThemeRefused = errors.New("theme refused")

type themeRefused string

func (t themeRefused) Error() string        { return string(t) }
func (t themeRefused) Is(target error) bool { return target == ErrThemeRefused }

// ThemeSite is the site whose theme changes, and what its host supplies.
type ThemeSite struct {
	Site storage.Site
	// CLIThemesDir is the legacy CLI-shipped themes directory, or "".
	CLIThemesDir string
	// NewRenderer builds the site's renderer; nil renders nothing (the
	// answer then says rendered: false).
	NewRenderer func() (SiteRenderer, error)
	// Emit logs the write's event; nil logs nothing.
	Emit func(action string, fields map[string]any)
	// Warn reports what went wrong after the switch (a failed render); nil
	// reports nothing.
	Warn func(format string, args ...any)
}

// ThemeSwitched is what a successful switch did.
type ThemeSwitched struct {
	Theme string
	// Rendered is true when the whole site was rendered again with the theme.
	// A failed render never undoes the switch: the next render uses it.
	Rendered bool
}

// SelectableThemes are the themes the site may switch to: installed, neither
// reserved nor a system directory, and drawable by the site's active shape.
// Sorted. ⭐ The list a refusal names, so a refusal never offers a theme the
// switch would refuse.
func SelectableThemes(site storage.Site, cliThemesDir string) ([]string, error) {
	present, err := installedThemes(site, cliThemesDir)
	if err != nil {
		return nil, err
	}
	shape, _ := bundle.GetActiveShapeName(site)
	out := make([]string, 0, len(present))
	for n := range present {
		if theme.Selectable(n) && theme.OfferedForShape(n, shape) {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}

// installedThemes are the themes the site has: a stylesheet or templates
// (theme.ListThemes), or, on a v5 site, a v5 definition the token contract
// accepts. ⭐ The second is what a v5 theme is: daryl is defined by its v5.json
// alone, so the stylesheet test missed it and the v5 picker offered a theme
// the switch called unknown.
func installedThemes(site storage.Site, cliThemesDir string) (map[string]bool, error) {
	names, err := theme.ListThemes(site, cliThemesDir)
	if err != nil {
		return nil, err
	}
	present := map[string]bool{}
	for _, n := range names {
		present[n] = true
	}
	if shape, _ := bundle.GetActiveShapeName(site); shape == "v5" {
		for n := range bundle.DefaultCoreBundle().Themes {
			if present[n] {
				continue
			}
			if t, err := theme.LoadV5Theme(site, n); err == nil && t != nil {
				present[n] = true
			}
		}
	}
	return present, nil
}

// SetTheme makes name the site's active theme, writes its stylesheet and
// renders the site again.
func SetTheme(ctx context.Context, c ThemeSite, name string) (*ThemeSwitched, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "pub.polis.themes.")
	if name == "" {
		return nil, themeRefused("theme is required")
	}
	choices, err := SelectableThemes(c.Site, c.CLIThemesDir)
	if err != nil {
		return nil, fmt.Errorf("list themes: %w", err)
	}
	options := "choose one of: " + strings.Join(choices, ", ")
	if len(choices) == 0 {
		options = "this site has no theme to choose"
	}
	// Reserved themes are never a site's choice: sols is the logged-out
	// landing theme and stardust is why.polis.pub's. (A site can still be put
	// on one through registry.json directly; this blocks choosing it.)
	if theme.IsReserved(name) {
		return nil, themeRefused(name + " is reserved and cannot be selected as a personal theme (" + options + ")")
	}
	// ⛔ One this site's shape can draw, as the picker offers: checked before
	// anything is changed, so a refused switch leaves the site as it was. A
	// theme the bundle declares for other shapes only is named as such; one
	// it does not declare at all is unknown.
	shape, _ := bundle.GetActiveShapeName(c.Site)
	_, declared := bundle.DefaultCoreBundle().Themes[name]
	if declared && theme.Selectable(name) && !theme.OfferedForShape(name, shape) {
		return nil, themeRefused(name + " is not offered for this site's shape (" + shape + "; " + options + ")")
	}
	present, err := installedThemes(c.Site, c.CLIThemesDir)
	if err != nil {
		return nil, fmt.Errorf("list themes: %w", err)
	}
	if !present[name] || !theme.Selectable(name) || !theme.OfferedForShape(name, shape) {
		return nil, themeRefused("Unknown theme: " + name + " (" + options + ")")
	}

	if err := theme.SetActiveTheme(c.Site, name); err != nil {
		return nil, fmt.Errorf("set theme: %w", err)
	}
	// The theme's own stylesheet, as the switch has always written it. A v5
	// theme defined by its tokens alone has none: its stylesheet is built from
	// them (the v5 render builds it again either way).
	err = theme.CopyCSS(c.Site, c.CLIThemesDir, name)
	if err != nil && shape == "v5" {
		err = theme.CopyV5CSS(c.Site, name)
	}
	if err != nil {
		return nil, fmt.Errorf("write the theme's stylesheet: %w", err)
	}

	// The write itself, logged first, so its event precedes what it caused.
	c.emit(ctx, "pub.polis.site.theme_switch", map[string]any{"theme": name})

	out := &ThemeSwitched{Theme: name}
	if c.NewRenderer != nil {
		r, err := c.NewRenderer()
		if err != nil {
			c.warn("theme switched to %s, but the site did not render: %v", name, err)
			return out, nil
		}
		mode, stats, err := RenderAfterChange(c.Site, r, "")
		if err != nil {
			c.warn("theme switched to %s, but the site did not render: %v", name, err)
			return out, nil
		}
		out.Rendered = true
		fields := map[string]any{"mode": mode}
		if stats != nil {
			fields["posts"] = stats.PostsRendered
			fields["comments"] = stats.CommentsRendered
		}
		c.emit(ctx, "pub.polis.site.render", fields)
	}
	return out, nil
}

func (c ThemeSite) emit(ctx context.Context, action string, fields map[string]any) {
	if c.Emit != nil {
		c.Emit(action, EventFields(ctx, "pub.polis.site.set_theme", MarkerOf(GrantFrom(ctx)), fields))
	}
}

func (c ThemeSite) warn(format string, args ...any) {
	if c.Warn != nil {
		c.Warn(format, args...)
	}
}

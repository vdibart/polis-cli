// Package bundle provides types and loading for polis bundles.
//
// A bundle is a namespaced package that declares content types, events,
// rendering, and storage layout. The initial bundle pub.polis.core ships
// with the content types: post, comment, follow, dm, tag, and theme.
package bundle

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/notification"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// StreamShapeVersion is the single source of truth for the stream shape's
// version. Used by:
//   - The default-bundle declaration below (DefaultCoreBundle), so Patrol/Medic
//     resync triggers when this constant bumps.
//   - The render layer to cache-bust /stream.js in served HTML
//     (`<script src="/stream.js?v={{stream_shape_version}}" defer>`), so
//     browsers pick up new controller code instead of the stale cached copy.
//
// Bump this constant when shipping any user-visible change in stream.html,
// stream.js, stream-*.html partials, or stream.css. Granular history lives
// in git: `git log -- cli-go/pkg/bundle/bundle.go cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/`.
// Inline shape/theme comments below describe CURRENT invariants, not history.
//
// (The wire-format shape name remains "pub.polis.shapes.v4" / map key "v4"
// for backwards compatibility with installed tenants.)
const StreamShapeVersion = "1.8.67"

// reservedMounts are addresses the site's own pages answer: the owner's app
// (/_), the views (/pql) and the profile (/about). No content type may be
// mounted at one; content there would shadow the page, or the page the
// content (v5 spec 2.5 and 3.9).
var reservedMounts = map[string]bool{"_": true, "pql": true, "about": true}

// ReservedMount reports whether a content type may not be mounted at mount:
// one of the site's own pages (reservedMounts), or anywhere under /_, every
// address of which is the owner's interface and asks for a sign-in (v5 spec
// 3.9), so content there would be unreachable to readers or would collide
// with an owner route.
func ReservedMount(mount string) bool {
	m := strings.Trim(mount, "/")
	return reservedMounts[m] || strings.HasPrefix(m, "_/")
}

// checkMounts refuses a bundle with a type mounted where the site's own
// pages are. Every writer of bundle.json calls it, as every reader does
// through Validate.
func checkMounts(b *Bundle) error {
	for typeName, ct := range b.Types {
		if ct.Mount != "" && ReservedMount(ct.Mount) {
			return fmt.Errorf("type %s: mount %q is reserved for the site's own pages", typeName, ct.Mount)
		}
	}
	return nil
}

// V5ShapeVersion is the v5 shape's own version: the cards-and-menu public
// site. It is never StreamShapeVersion, which every v4 page carries in its
// controller URL: sharing it would change v4 output whenever v5 moved.
// Bump it with any change under fixtures/pub.polis.core/shapes/v5/.
const V5ShapeVersion = "0.3.24"

// Bundle represents a bundle.json declaration.
type Bundle struct {
	Name        string                 `json:"name"`
	Version     string                 `json:"version"`
	Description string                 `json:"description,omitempty"`
	Handler     Handler                `json:"handler"`
	DS          *DSConfig              `json:"ds,omitempty"`
	Types       map[string]ContentType `json:"types"`
	Shapes      map[string]*Shape      `json:"shapes,omitempty"`
	Themes      map[string]*Theme      `json:"themes,omitempty"`
	Artifacts   []string               `json:"artifacts,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// Shape declares a rendering approach: a set of templates and supporting
// partials that produce HTML for a class of polis output (e.g., blog page
// rendering, v4 infinity-stream).
type Shape struct {
	Name       string            `json:"name"`
	Version    string            `json:"version"`
	Entry      map[string]string `json:"entry"`
	Partials   []string          `json:"partials,omitempty"`
	DefaultCSS string            `json:"default_css,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// Theme declares a CSS-only presentation layer compatible with one or more
// shapes. Metadata lives in bundle.json; the CSS file lives in the bundle's
// themes/<name>/ directory.
//
// DisplayName is a human-facing label used by UI pickers. When empty, the
// picker falls back to Name. Used to keep tenant-data (registry FQNs,
// directory names, Medic remediation logic) stable while presenting a
// friendlier label to users — e.g. studio13-nk is stored internally but
// labeled "studio13" to match the original brand.
type Theme struct {
	Name             string   `json:"name"`
	Version          string   `json:"version"`
	CSS              string   `json:"css"`
	DisplayName      string   `json:"display_name,omitempty"`
	CompatibleShapes []string `json:"compatible_shapes,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// Handler declares how the system invokes this bundle.
type Handler struct {
	Type string `json:"type"` // "builtin", "executable", "http"
	Path string `json:"path,omitempty"`
	URL  string `json:"url,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// DSConfig holds discovery service integration settings.
type DSConfig struct {
	SubscribesTo []string `json:"subscribes_to,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// ContentType declares a single content type within a bundle.
//
// Private types (R18-14, 2026-05-18): the `Private` flag marks
// content types whose data is owner-private — reads must require
// auth even on the v1 API. The webapp's
// `webapp/internal/api/router.go:isPrivateContentType` reads this flag
// directly and fails closed: a type is public on /v1/ only if this
// bundle declares it with Private false, so a new private type needs
// nothing beyond the flag. `TestIsPrivateContentType_Parity` and
// `TestEveryV1ContentTypeIsClassified` in the api package pin it.
type ContentType struct {
	Dir           string             `json:"dir"`
	Mount         string             `json:"mount,omitempty"`
	Renderer      string             `json:"renderer,omitempty"`
	Storage       *StorageConfig     `json:"storage,omitempty"`
	Emits         []string           `json:"emits,omitempty"`
	Notifications []NotificationRule `json:"notifications,omitempty"`
	Private       bool               `json:"private,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// StorageConfig controls how content files are organized on disk.
type StorageConfig struct {
	Pattern    string `json:"pattern"`               // "dated" or "flat"
	DateFormat string `json:"date_format,omitempty"` // e.g. "YYYYMMDD"
	Versions   bool   `json:"versions,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// NotificationRule declares when and how to notify users about events.
type NotificationRule struct {
	ID        string `json:"id"`
	On        string `json:"on"`
	Relevance string `json:"relevance"`
	Template  string `json:"template"`
	Icon      string `json:"icon,omitempty"`
	Enabled   *bool  `json:"enabled,omitempty"` // nil = true (default enabled)
	Batch     string `json:"batch,omitempty"`
	// Extra: members this build does not model, kept on save (extra.go).
	Extra map[string]json.RawMessage `json:"-"`
}

// IsEnabled returns whether this notification rule is active.
func (n *NotificationRule) IsEnabled() bool {
	if n.Enabled == nil {
		return true
	}
	return *n.Enabled
}

// LoadBundle reads and parses a bundle.json file.
func LoadBundle(path string) (*Bundle, error) {
	data, err := storage.ReadAtPath(path)
	if err != nil {
		return nil, fmt.Errorf("read bundle %s: %w", path, err)
	}
	return parseBundle(data, path)
}

// LoadBundleAt reads and parses the bundle.json stored at key on a site.
//
// ⭐ It is LoadBundle through the site's store, for code that holds a handle
// rather than a directory. An absent key is an error wrapping
// storage.ErrNotFound, as an absent path was for LoadBundle, so a caller's
// "no bundle here" branch reads the same either way.
func LoadBundleAt(site storage.Site, key string) (*Bundle, error) {
	if !site.Valid() {
		return nil, fmt.Errorf("read bundle %s: site handle is not usable", key)
	}
	data, err := site.Store().Get(context.Background(), key)
	if err != nil {
		return nil, fmt.Errorf("read bundle %s: %w", key, err)
	}
	return parseBundle(data, key)
}

// parseBundle is the parse and validation both loaders share; name only
// labels the errors.
func parseBundle(data []byte, name string) (*Bundle, error) {
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, fmt.Errorf("parse bundle %s: %w", name, err)
	}

	if err := b.Validate(); err != nil {
		return nil, fmt.Errorf("invalid bundle %s: %w", name, err)
	}

	return &b, nil
}

// MergeDefaults adds any content types, shapes, or themes from defaults that
// are missing in b. Existing entries in b are never overwritten. Returns true
// if any entries were added.
func (b *Bundle) MergeDefaults(defaults *Bundle) bool {
	added := false

	if b.Types == nil {
		b.Types = make(map[string]ContentType)
	}
	for name, ct := range defaults.Types {
		if _, exists := b.Types[name]; !exists {
			b.Types[name] = ct
			added = true
		}
	}

	if defaults.Shapes != nil {
		if b.Shapes == nil {
			b.Shapes = make(map[string]*Shape)
		}
		for name, sh := range defaults.Shapes {
			if _, exists := b.Shapes[name]; !exists {
				b.Shapes[name] = sh
				added = true
			}
		}
	}

	if defaults.Themes != nil {
		if b.Themes == nil {
			b.Themes = make(map[string]*Theme)
		}
		for name, th := range defaults.Themes {
			if _, exists := b.Themes[name]; !exists {
				b.Themes[name] = th
				added = true
			}
		}
	}

	return added
}

// UnionThemeShapes adds to each theme b already declares every compatible shape
// the same theme declares in defaults, and returns the names of the themes it
// changed, sorted. Nothing else about a theme is touched, and nothing is ever
// removed: a shape b lists that defaults does not is a tenant's own addition
// and stays. A theme defaults does not declare, or b does not, is left alone —
// MergeDefaults provisions whole missing themes.
//
// ⛔ It exists because MergeDefaults never touches an existing entry, so a
// site created before a theme gained a shape keeps the old list for good.
// Union only, because add-only cannot undo a tenant's edit. Do not widen it to
// other theme fields.
func (b *Bundle) UnionThemeShapes(defaults *Bundle) []string {
	var changed []string
	for name, th := range b.Themes {
		def, ok := defaults.Themes[name]
		if !ok || th == nil || def == nil {
			continue
		}
		added := false
		for _, s := range def.CompatibleShapes {
			if !containsString(th.CompatibleShapes, s) {
				th.CompatibleShapes = append(th.CompatibleShapes, s)
				added = true
			}
		}
		if added {
			changed = append(changed, name)
		}
	}
	sort.Strings(changed)
	return changed
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// SaveBundle writes a bundle to disk as JSON.
func SaveBundle(path string, b *Bundle) error {
	// Stays: ⛔ 0755, and the two reasons an earlier comment here gave for 0700 were BOTH
	// FALSE. A bundle does NOT live under .polis — every caller passes
	// content/pub.polis.core/bundle.json, which is SERVED CONTENT — and the write
	// below is storage.WriteAtPath, not an atomicfile write. On a fresh path that
	// comment produced content/ and content/pub.polis.core/ at 0700, unreadable by
	// anything but the owner; it was masked only because Init, Tailor and Medic
	// create the directory at 0755 first.
	//
	// It stays off the interface because WriteAtPath creates parents at 0755
	// anyway, so this line is belt and braces for a caller that passes a path
	// whose parent does not exist.
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { //nolint:gosec // G301: served content, not .polis (see above)
		return fmt.Errorf("create bundle dir: %w", err)
	}
	data, err := marshalBundle(b)
	if err != nil {
		return err
	}
	return storage.WriteAtPath(path, data)
}

// SaveBundleAt writes a bundle as JSON at key on a site.
//
// ⭐ SaveBundle through the site's store. Put creates the parents, at 0755
// outside .polis (a bundle is served content), so the belt-and-braces
// MkdirAll SaveBundle keeps has nothing to do here. On a filesystem the write
// lands in place, as SaveBundle's WriteAtPath does, so an existing
// bundle.json keeps its mode.
func SaveBundleAt(site storage.Site, key string, b *Bundle) error {
	if !site.Valid() {
		return fmt.Errorf("write bundle %s: site handle is not usable", key)
	}
	data, err := marshalBundle(b)
	if err != nil {
		return err
	}
	return site.Store().Put(context.Background(), key, data)
}

func marshalBundle(b *Bundle) ([]byte, error) {
	if err := checkMounts(b); err != nil {
		return nil, fmt.Errorf("refusing to write bundle: %w", err)
	}
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal bundle: %w", err)
	}
	return append(data, '\n'), nil
}

// Validate checks that the bundle declaration is well-formed.
func (b *Bundle) Validate() error {
	if b.Name == "" {
		return fmt.Errorf("bundle name is required")
	}
	// Reserved substrings used by the FQN parser for theme/shape references
	// (e.g. pub.polis.themes.vice, pub.polis.shapes.v3).
	if strings.Contains(b.Name, ".themes.") {
		return fmt.Errorf("bundle name %q cannot contain reserved substring %q", b.Name, ".themes.")
	}
	if strings.Contains(b.Name, ".shapes.") {
		return fmt.Errorf("bundle name %q cannot contain reserved substring %q", b.Name, ".shapes.")
	}
	if b.Version == "" {
		return fmt.Errorf("bundle version is required")
	}
	if b.Handler.Type == "" {
		return fmt.Errorf("handler type is required")
	}
	switch b.Handler.Type {
	case "builtin":
		// no extra fields needed
	case "executable":
		if b.Handler.Path == "" {
			return fmt.Errorf("executable handler requires path")
		}
	case "http":
		if b.Handler.URL == "" {
			return fmt.Errorf("http handler requires url")
		}
	default:
		return fmt.Errorf("unknown handler type: %s", b.Handler.Type)
	}

	dirs := make(map[string]bool)
	mounts := make(map[string]bool)
	notifIDs := make(map[string]bool)

	for typeName, ct := range b.Types {
		if ct.Dir == "" {
			return fmt.Errorf("type %s: dir is required", typeName)
		}
		if dirs[ct.Dir] {
			return fmt.Errorf("type %s: duplicate dir %q", typeName, ct.Dir)
		}
		dirs[ct.Dir] = true

		if ct.Mount != "" {
			if ReservedMount(ct.Mount) {
				return fmt.Errorf("type %s: mount %q is reserved for the site's own pages", typeName, ct.Mount)
			}
			if mounts[ct.Mount] {
				return fmt.Errorf("type %s: duplicate mount %q", typeName, ct.Mount)
			}
			mounts[ct.Mount] = true
		}

		for _, n := range ct.Notifications {
			if n.ID == "" {
				return fmt.Errorf("type %s: notification missing id", typeName)
			}
			if notifIDs[n.ID] {
				return fmt.Errorf("type %s: duplicate notification id %q", typeName, n.ID)
			}
			notifIDs[n.ID] = true
			if n.On == "" {
				return fmt.Errorf("type %s: notification %s missing on field", typeName, n.ID)
			}
			if n.Relevance == "" {
				return fmt.Errorf("type %s: notification %s missing relevance", typeName, n.ID)
			}
			if n.Template == "" {
				return fmt.Errorf("type %s: notification %s missing template", typeName, n.ID)
			}
		}
	}

	for shapeName, sh := range b.Shapes {
		if sh == nil {
			return fmt.Errorf("shape %s: declaration is nil", shapeName)
		}
		if sh.Name == "" {
			return fmt.Errorf("shape %s: name is required", shapeName)
		}
		if sh.Name != shapeName {
			return fmt.Errorf("shape %s: name %q does not match map key", shapeName, sh.Name)
		}
		if sh.Version == "" {
			return fmt.Errorf("shape %s: version is required", shapeName)
		}
		if len(sh.Entry) == 0 {
			return fmt.Errorf("shape %s: entry map is required and non-empty", shapeName)
		}
	}

	for themeName, th := range b.Themes {
		if th == nil {
			return fmt.Errorf("theme %s: declaration is nil", themeName)
		}
		if th.Name == "" {
			return fmt.Errorf("theme %s: name is required", themeName)
		}
		if th.Name != themeName {
			return fmt.Errorf("theme %s: name %q does not match map key", themeName, th.Name)
		}
		if th.Version == "" {
			return fmt.Errorf("theme %s: version is required", themeName)
		}
		if th.CSS == "" {
			return fmt.Errorf("theme %s: css is required", themeName)
		}
	}

	return nil
}

// ContentDir returns the source content directory for a type, relative to site root.
// Example: ContentDir("pub.polis.post") → "content/pub.polis.core/post"
func (b *Bundle) ContentDir(typeName string) (string, error) {
	ct, ok := b.Types[typeName]
	if !ok {
		return "", fmt.Errorf("unknown content type: %s", typeName)
	}
	return filepath.Join("content", b.Name, ct.Dir), nil
}

// MountDir returns the rendered output directory for a type, relative to site root.
// Returns the mount path without the leading slash.
// Example: MountDir("pub.polis.post") → "posts"
func (b *Bundle) MountDir(typeName string) (string, error) {
	ct, ok := b.Types[typeName]
	if !ok {
		return "", fmt.Errorf("unknown content type: %s", typeName)
	}
	if ct.Mount == "" {
		return "", fmt.Errorf("type %s has no mount point", typeName)
	}
	return strings.TrimPrefix(ct.Mount, "/"), nil
}

// PrivateDir returns the private state directory for a type, relative to site root.
// Example: PrivateDir("pub.polis.post") → ".polis/bundles/pub.polis.core/posts"
// Note: uses plural form (posts, comments) to distinguish from public singular dirs.
func (b *Bundle) PrivateDir(typeName string) (string, error) {
	ct, ok := b.Types[typeName]
	if !ok {
		return "", fmt.Errorf("unknown content type: %s", typeName)
	}
	// Private dirs use plural: post→posts, comment→comments
	plural := ct.Dir + "s"
	return filepath.Join(".polis", "bundles", b.Name, plural), nil
}

// ShapeDir returns the per-tenant installed directory for a shape's templates,
// relative to site root.
// Example: ShapeDir("v3") → ".polis/bundles/pub.polis.core/shapes/v3"
func (b *Bundle) ShapeDir(shapeName string) (string, error) {
	if _, ok := b.Shapes[shapeName]; !ok {
		return "", fmt.Errorf("unknown shape: %s", shapeName)
	}
	return filepath.Join(".polis", "bundles", b.Name, "shapes", shapeName), nil
}

// GetShape returns the Shape declaration for the given name, or an error if
// not declared in this bundle.
func (b *Bundle) GetShape(name string) (*Shape, error) {
	sh, ok := b.Shapes[name]
	if !ok {
		return nil, fmt.Errorf("shape %q not declared in bundle %s", name, b.Name)
	}
	return sh, nil
}

// ThemeDir returns the per-tenant installed directory for a theme's assets,
// relative to site root.
// Example: ThemeDir("vice") → ".polis/bundles/pub.polis.core/themes/vice"
func (b *Bundle) ThemeDir(themeName string) (string, error) {
	if _, ok := b.Themes[themeName]; !ok {
		return "", fmt.Errorf("unknown theme: %s", themeName)
	}
	return filepath.Join(".polis", "bundles", b.Name, "themes", themeName), nil
}

// GetTheme returns the Theme declaration for the given name, or an error if
// not declared in this bundle.
func (b *Bundle) GetTheme(name string) (*Theme, error) {
	th, ok := b.Themes[name]
	if !ok {
		return nil, fmt.Errorf("theme %q not declared in bundle %s", name, b.Name)
	}
	return th, nil
}

// SourceToMountPath maps a source-relative path to its current mount-relative path.
// For example, "content/pub.polis.core/post/20260302/slug.html" becomes
// "posts/20260302/slug.html" using the post type's mount config.
// Returns the original path unchanged if no mapping is found.
func (b *Bundle) SourceToMountPath(path string) string {
	// ⭐ A post at a path its author chose has its page AT that path, no mount.
	if p, custom := postpath.FromSource(path); custom {
		return strings.TrimPrefix(p, "/") + ".md"
	}
	for _, ct := range b.Types {
		if ct.Mount == "" {
			continue
		}
		contentPrefix := filepath.Join("content", b.Name, ct.Dir) + "/"
		if strings.HasPrefix(path, contentPrefix) {
			rest := strings.TrimPrefix(path, contentPrefix)
			mountDir := strings.TrimPrefix(ct.Mount, "/")
			return filepath.Join(mountDir, rest)
		}
	}
	return path
}

// MountToSourcePath maps a mount-relative path back to its source-relative
// content path — the inverse of SourceToMountPath. For example,
// "comments/20260302/slug.md" becomes
// "content/pub.polis.core/comment/20260302/slug.md" using the comment type's
// mount config. Returns the original path unchanged if no mapping is found.
//
// This backs the mount→content ".md" alias. Comments were historically
// mis-registered with the discovery service at the mount URL
// (/comments/<…>.md) instead of the canonical content/<…>.md. Those DS URLs are signature-bound + the (type,url) upsert key, so
// they cannot be edited; this mapping lets the mount URL resolve to the real
// signed artifact. It is a permanent compatibility shim, not a data migration.
func (b *Bundle) MountToSourcePath(path string) string {
	for _, ct := range b.Types {
		if ct.Mount == "" {
			continue
		}
		mountPrefix := strings.TrimPrefix(ct.Mount, "/") + "/"
		if strings.HasPrefix(path, mountPrefix) {
			rest := strings.TrimPrefix(path, mountPrefix)
			return filepath.Join("content", b.Name, ct.Dir, rest)
		}
	}
	return path
}

// AllEmittedEvents returns all event names emitted by all types in this bundle.
func (b *Bundle) AllEmittedEvents() []string {
	var events []string
	for _, ct := range b.Types {
		events = append(events, ct.Emits...)
	}
	return events
}

// AllNotificationRules returns all enabled notification rules across all types.
func (b *Bundle) AllNotificationRules() []NotificationRule {
	var rules []NotificationRule
	for _, ct := range b.Types {
		for _, r := range ct.Notifications {
			if r.IsEnabled() {
				rules = append(rules, r)
			}
		}
	}
	return rules
}

// MatchesEvent returns true if the given event name matches any subscribes_to pattern.
func (b *Bundle) MatchesEvent(eventName string) bool {
	if b.DS == nil {
		return false
	}
	for _, pattern := range b.DS.SubscribesTo {
		if matchGlob(pattern, eventName) {
			return true
		}
	}
	return false
}

// TypeForEvent returns the content type name that emits the given event, or "" if none.
func (b *Bundle) TypeForEvent(eventName string) string {
	for typeName, ct := range b.Types {
		for _, e := range ct.Emits {
			if e == eventName {
				return typeName
			}
		}
	}
	return ""
}

// matchGlob performs simple glob matching where * matches any suffix.
func matchGlob(pattern, s string) bool {
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(s, prefix)
	}
	return pattern == s
}

// iconLookup maps bundle icon names to display characters.
var iconLookup = map[string]string{
	"pencil":   "\U0001F4DD",
	"comment":  "\U0001F4AC",
	"prayer":   "\U0001F514",
	"check":    "\u2713",
	"x":        "\u2717",
	"follow":   "\U0001F464",
	"unfollow": "\U0001F464",
}

// NotificationRules converts all bundle notification declarations into notification.Rule structs.
func (b *Bundle) NotificationRules() []notification.Rule {
	var rules []notification.Rule
	for _, ct := range b.Types {
		for _, nr := range ct.Notifications {
			enabled := true
			if nr.Enabled != nil {
				enabled = *nr.Enabled
			}
			icon := nr.Icon
			if mapped, ok := iconLookup[nr.Icon]; ok {
				icon = mapped
			}
			rule := notification.Rule{
				ID:        nr.ID,
				EventType: nr.On,
				Enabled:   enabled,
				Filter:    notification.RuleFilter{Relevance: nr.Relevance},
				Template:  notification.RuleTemplate{Icon: icon, Message: nr.Template},
			}
			if nr.Batch != "" {
				rule.Batch = true
				rule.BatchWindow = nr.Batch
			}
			rules = append(rules, rule)
		}
	}
	return rules
}

// DefaultCoreBundle returns the default pub.polis.core bundle definition.
//
// step-06/6.f.1: per-content-type Notifications removed from this
// definition. They now live in BundleRegistry.Notifications (private
// per-tenant config under .polis/bundles/registry.json) — see
// defaultNotificationRules in config.go for the canonical set.
// Patrol/Medic relocates notifications from existing tenants'
// bundle.json on each healing cycle (see medic.go
// migrateNotificationRulesToRegistry).
// RetiredThemeNames are theme names earlier releases shipped that the current
// bundle no longer declares: _base (folded into _shared) and classic (renamed
// daryl, 2026-11-18). ⛔ A site's own bundle.json only ever gains themes
// (MergeDefaults is add-only), so an old site still declares a retired name;
// nothing may offer one as a choice (theme.Selectable), and its leftover
// directory is cleared as drift, never kept as the user's own theme.
var RetiredThemeNames = []string{"_base", "classic"}

// IsRetiredTheme reports whether name, short or fully qualified, is retired.
func IsRetiredTheme(name string) bool {
	n := strings.TrimPrefix(name, "pub.polis.themes.")
	for _, r := range RetiredThemeNames {
		if n == r {
			return true
		}
	}
	return false
}

func DefaultCoreBundle() *Bundle {
	return &Bundle{
		Name:        "pub.polis.core",
		Version:     "1.0.0",
		Description: "Core polis content types",
		Handler:     Handler{Type: "builtin"},
		DS:          &DSConfig{SubscribesTo: []string{"pub.polis.*"}},

		// ⛔ ADDING AN EMIT TO AN EXISTING TYPE IS A FLEET MIGRATION, NOT AN
		// EDIT. Patrol and Tailor compare a tenant's bundle.json against these
		// defaults as a superset test (`want ⊆ got`), MergeDefaults only adds
		// whole missing TYPES, and both remediations FLAG per-field drift
		// rather than repairing it — deliberately, to protect tenant edits. So
		// a new name here puts every existing tenant into drift that no cycle
		// heals. Removing one is free, which is why close-out E1 dropped the
		// five events nothing emitted. `pub.polis.post.unpublished` /
		// `pub.polis.comment.unpublished` were ADDED (E1-R2) only behind a
		// named migration — medic.UnpublishedEmits and Tailor's
		// checkUnpublishedEmitsMigration — shipped a deploy EARLIER, so every
		// tenant carried them before these defaults asked for them. The next
		// addition needs the same: migration first, declaration after.
		// TestDefaultsDeclareNoEventMigratedTenantsLack holds this.
		Types: map[string]ContentType{
			"pub.polis.post": {
				Dir:      "post",
				Mount:    "/posts",
				Renderer: "html",
				Storage:  &StorageConfig{Pattern: "dated", DateFormat: "YYYYMMDD", Versions: true},
				// ⚠️ Every name here is a claim that this software emits that
				// event. `pub.polis.post.removed` was not: unpublishing emits
				// `pub.polis.post.unpublished`, from the DS — declared behind
				// the E1-R2 migration (see the rollout note above).
				Emits: []string{"pub.polis.post.published", "pub.polis.post.republished", "pub.polis.post.unpublished"},
			},
			"pub.polis.comment": {
				Dir:      "comment",
				Mount:    "/comments",
				Renderer: "html",
				Storage:  &StorageConfig{Pattern: "dated", DateFormat: "YYYYMMDD", Versions: false},
				Emits: []string{
					"pub.polis.comment.published", "pub.polis.comment.republished", "pub.polis.comment.unpublished",
					"pub.polis.comment.blessing.requested", "pub.polis.comment.blessing.granted", "pub.polis.comment.blessing.denied",
				},
			},
			"pub.polis.follow": {
				Dir:     "follow",
				Mount:   "/follow",
				Emits:   []string{"pub.polis.follow.announced", "pub.polis.follow.removed"},
				Private: true, // owner's outbound follow list — auth required on v1 API reads
			},
			"pub.polis.dm": {
				Dir:     "dm",
				Storage: &StorageConfig{Pattern: "flat"},
				Private: true, // encrypted at rest; previews decrypted server-side only for owner
			},
			"pub.polis.tag": {
				Dir:     "tag",
				Mount:   "/tags",
				Storage: &StorageConfig{Pattern: "flat"},
				Emits:   []string{"pub.polis.tag.applied", "pub.polis.tag.removed"},
			},
			"pub.polis.attestation": {
				// A signed claim one party makes about someone or something
				// else. It shares pub.polis.tag's ENVELOPE and none of its
				// concept: a tag is a category an author puts on their own
				// reading, an attestation is other-directed and happens at a
				// moment. Same serialisation, different noun — which is why
				// this is a sibling type rather than a widening of tag.
				//
				// Declaring it is the whole migration. Medic's MergeDefaults
				// carries it into every existing tenant's bundle.json and
				// Tailor does the same for self-hosters, so no migration
				// script is needed or wanted.
				//
				// ⚠️ Patrol deep-compares Dir, Mount, Storage.Pattern and
				// Emits against these values on every sweep, so a difference
				// here is permanent drift on every tenant. Singular dir,
				// plural mount, matching tag→/tags and post→/posts.
				//
				// `pub.polis.attestation.withdrawn` is produced by the DS when
				// a registered record carries attestation.PredicateWithdrawal
				// (discovery-service/core/handlers/content.ts). Withdrawal is a
				// signed record ADDED, never a file deleted — a 404 must never
				// read as a retraction. ⚠️ Unlike this pair, the license and
				// theme events below are declared and never emitted.
				Dir:     "attestation",
				Mount:   "/attestations",
				Storage: &StorageConfig{Pattern: "flat"},
				Emits:   []string{"pub.polis.attestation.issued", "pub.polis.attestation.withdrawn"},
			},
			"pub.polis.actor": {
				// An OPERATOR's signed registry of the system actors it runs —
				// each entry naming the actor's domain, whose authority it
				// exercises, and the actions the operator EXPECTS it to
				// perform.
				//
				// ⛔ EXPECTED, NEVER ALLOWED. This is not an allow-list and
				// nothing enforces it. The operator holds the actor's key by
				// definition, so a published list is a norm whose violation is
				// OBSERVABLE, not one the protocol blocks. The remedy is
				// social — remediation, apology, reputation.
				//
				// ⛔ NO `Private` FLAG, AND THAT IS THE WHOLE POINT. The
				// closest STRUCTURAL precedent is pub.polis.follow — a
				// singular type name, one file that is a LIST, per-item
				// events — and follow ships `Private: true`. Copying it here
				// would put the registry behind auth, which silently destroys
				// the only property it has: that a STRANGER can fetch it and
				// check a claim without our infrastructure. Structurally
				// follow; publicly license.
				//
				// ⛔ It is NOT operator-only. A self-hoster running their own
				// actors IS an operator and publishes their own registry —
				// which is what keeps the registry check identical
				// self-hosted, with no hosted-only special case. Declared for
				// everyone, present on some: exactly pub.polis.license, where
				// a tenant with no terms simply has no license.json.
				//
				// ⚠️ Dir and Mount are user-configurable, which is why
				// discovery is by the `actor_registry` pointer in
				// .well-known/polis and never by this path.
				Dir:     "actor",
				Mount:   "/actors",
				Storage: &StorageConfig{Pattern: "flat"},
				Emits: []string{
					"pub.polis.actor.registered", "pub.polis.actor.reregistered", "pub.polis.actor.withdrawn",
				},
			},
			"pub.polis.license": {
				// A site's OUTBOUND terms: what third parties may do with work
				// this author made. Deliberately not adjacent to policies/,
				// which is the INBOUND grammar (who may comment on me) — the
				// two share a noun and nothing else, and putting them side by
				// side invites exactly that conflation.
				//
				// Declaring it a content type means dispatch, the v1 API,
				// Patrol inventory, Medic heal, and the rendered terms page all
				// come free — the terms page falls out of `mount` rather than
				// needing its own renderer.
				//
				// ⚠️ Dir and Mount are user-configurable, which is why
				// discovery is by the `license` pointer in .well-known/polis
				// and never by this path.
				Dir:   "license",
				Mount: "/license",
				// No Emits. Stating or withdrawing terms writes a signed file
				// and a local log line; nothing goes on the network, so there
				// is no event to declare. `pub.polis.license.stated` and
				// `.withdrawn` were declared here and emitted by nothing.
			},
			"pub.polis.theme": {
				// Singular Dir matches the convention of other content types
				// (post, comment, follow, dm, tag). PrivateDir would yield
				// .polis/bundles/<bundle>/themes (note: PrivateDir uses plural
				// suffix, so "theme" → "themes" — matches ThemeDir output).
				Dir:     "theme",
				Storage: &StorageConfig{Pattern: "flat"},
				// No Emits. Installing or switching a theme is local, and
				// `pub.polis.theme.installed` / `.removed` were declared here
				// and emitted by nothing.
			},
		},
		Shapes: map[string]*Shape{
			"v3": {
				Name:    "v3",
				Version: "1.0.0",
				Entry: map[string]string{
					"post":           "post.html",
					"comment":        "comment.html",
					"comment_inline": "comment-inline.html",
					"index":          "index.html",
					"archive":        "posts.html",
					"tag":            "tag.html",
					"tag_index":      "tag-index.html",
				},
				Partials: []string{
					"snippets/about.html",
					"snippets/also-reading.html",
					"snippets/blessed-comment.html",
					"snippets/comment-item.html",
					"snippets/polis-widget.html",
					"snippets/post-item.html",
				},
				DefaultCSS: "themes/_shared/base.css",
			},
			"v4": {
				// v4 SHAPE — stream-shell artifact. Each per-post URL renders
				// as a static HTML file via `polis render`: stream shell +
				// focus post inlined + adjacent sibling excerpts (newer-
				// direction rail above, older-direction rail below). Same
				// artifact whether hosted or self-hosted; logged-out / public
				// view of a polis site.
				//
				// Cross-tenant body-extraction protocol: the focus body MUST
				// remain wrapped in <main class="focus-content"
				// data-polis-focus="true">. Cross-tenant fetchers select on
				// that <main> element. DO NOT rename or restructure without
				// coordinating a protocol change.
				//
				// Bumping StreamShapeVersion triggers NeedsRefresh on every
				// tenant's next Patrol cycle → Medic EnsureReferencePayload
				// installs the new SHAPE files + cache-busts /stream.js via
				// the controller-script ?v= query param. History lives in
				// git: see the StreamShapeVersion doc comment at the top of
				// this file for the recommended log query.
				Name:    "v4",
				Version: StreamShapeVersion,
				Entry: map[string]string{
					// stream-post.html is the only live entry template (included
					// via {{> stream-post}} for the SSR focus/sibling posts).
					// Comment/profile/mention/dm entries render client-side in
					// stream.js; their SSR templates were dead scaffolding and
					// were removed.
					"stream": "stream.html",
					"post":   "stream-post.html",
				},
				Partials: []string{
					"snippets/sentence-filter.html",
				},
				DefaultCSS: "themes/_shared/base.css",
			},
			"v5": {
				// v5 SHAPE — the public site as cards under a menu (posts ·
				// comments · about · following), drawn from the theme token
				// contract. Installed everywhere, active nowhere until a site
				// is switched to it: nothing in the code selects v5.
				//
				// Every item renders to one canonical page; a view is the
				// frame with every card of its sentence. The frame and each
				// kind of item are one template each, and a card is the same
				// HTML wherever it appears.
				Name:    "v5",
				Version: V5ShapeVersion,
				Entry: map[string]string{
					"frame":     "frame.html",
					"post":      "post.html",
					"comment":   "comment.html",
					"about":     "about.html",
					"following": "following.html",
					"person":    "person.html",
				},
			},
		},
		Themes: map[string]*Theme{
			// _shared holds CSS extracted from the per-theme files —
			// rules byte-identical across the extraction-pool themes
			// (especial, especial-light, sols, studio13, vice, zane,
			// turbo) live here once. Each per-theme file overrides
			// only what's distinctive. _shared is a system theme,
			// not user-selectable (theme.isValidTheme excludes it).
			"_shared": {
				Name:             "_shared",
				Version:          "1.2.0",
				CSS:              "base.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4"},
			},
			"especial": {
				Name:             "especial",
				Version:          "1.1.0",
				CSS:              "especial.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			"especial-light": {
				Name:             "especial-light",
				Version:          "1.1.0",
				CSS:              "especial-light.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			"sols": {
				Name:             "sols",
				Version:          "1.1.0",
				CSS:              "sols.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			// daryl and the Elwood pair: v5 only, defined by their v5.json
			// alone (the token contract; no v3/v4 CSS). Declared here so every
			// tenant's registry lists them: an installed theme dir the manifest
			// does not declare is an orphan, which Medic quarantines and Tailor
			// flags. daryl is offered to v5 sites; the Elwood pair is reserved
			// (theme.IsReserved) until it joins v5.
			"daryl": {
				Name:             "daryl",
				Version:          "1.0.0",
				CSS:              "v5.json",
				DisplayName:      "daryl",
				CompatibleShapes: []string{"pub.polis.shapes.v5"},
			},
			"elwood-signal": {
				Name:             "elwood-signal",
				Version:          "1.0.0",
				CSS:              "v5.json",
				CompatibleShapes: []string{"pub.polis.shapes.v5"},
			},
			"elwood-noise": {
				Name:             "elwood-noise",
				Version:          "1.0.0",
				CSS:              "v5.json",
				CompatibleShapes: []string{"pub.polis.shapes.v5"},
			},
			// stardust: reserved light theme for why.polis.pub (v4 stream only).
			// CSS-only delta from the shape; reserved from the picker like sols.
			"stardust": {
				Name:             "stardust",
				Version:          "1.0.0",
				CSS:              "stardust.css",
				CompatibleShapes: []string{"pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			// studio13 + studio13-nk: paired themes preserving brand
			// identity across the v3→v4 split. studio13 (stream-only) is
			// CSS-only against the shared markup selectors. studio13-nk
			// (blog-only) keeps the HTML overrides + distinctive CSS that
			// pre-rename studio13 tenants depended on. DisplayName on
			// studio13-nk renders as "studio13" in the picker — the
			// rename is tenant-data-hygiene, not a branding change. The
			// shape-aware picker filter (CompatibleShapes) ensures only
			// one of the two appears for any given tenant's active shape.
			"studio13": {
				Name:             "studio13",
				Version:          "1.0.0",
				CSS:              "studio13.css",
				CompatibleShapes: []string{"pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			"studio13-nk": {
				Name:             "studio13-nk",
				Version:          "1.0.1",
				CSS:              "studio13-nk.css",
				DisplayName:      "studio13",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v5"},
			},
			"turbo": {
				Name:             "turbo",
				Version:          "1.1.0",
				CSS:              "turbo.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			"vice": {
				Name:             "vice",
				Version:          "1.1.0",
				CSS:              "vice.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
			"zane": {
				Name:             "zane",
				Version:          "1.1.0",
				CSS:              "zane.css",
				CompatibleShapes: []string{"pub.polis.shapes.v3", "pub.polis.shapes.v4", "pub.polis.shapes.v5"},
			},
		},
		Artifacts: []string{"index.jsonl"},
	}
}

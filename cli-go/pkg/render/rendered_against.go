package render

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/bundle"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// RenderedAgainstKey is the record of the payload a site's pages were last
// fully rendered against: private, derived, and rewritten by every full
// re-render the operator runs.
const RenderedAgainstKey = ".polis/render/rendered-against.json"

type renderedAgainst struct {
	Payload string `json:"payload"`
}

// PayloadDigest is a digest of everything the binary ships that a site's
// rendered pages are drawn from: the site's active shape and theme as
// installed in its bundle (each file the reference payload ships for them,
// read from the site), the shared theme files, and the shape and widget
// versions the pages name.
//
// ⛔ NOT a shape version. Deploys have changed v5.css, v5.js and person.html
// without moving V5ShapeVersion, so a version alone said "nothing changed"
// while every page was drawn from the old files. The bytes decide.
//
// ⚠️ It reads the INSTALLED files, not the embedded ones: they are what a
// render uses, and Medic brings them in line with the binary's before it asks.
func PayloadDigest(site storage.Site) string {
	shape, _ := bundle.GetActiveShapeName(site)
	if shape == "" {
		shape = "v5"
	}
	themeName, _ := bundle.GetActiveThemeName(site)
	h := sha256.New()
	fmt.Fprintf(h, "shape\x00%s\x00theme\x00%s\x00widget\x00%s\x00v4\x00%s\x00v5\x00%s\x00",
		shape, themeName, WidgetVersion, bundle.StreamShapeVersion, bundle.V5ShapeVersion)

	const core = "pub.polis.core"
	dirs := []string{"themes/_shared"}
	if payloadName(shape) {
		dirs = append(dirs, "shapes/"+shape)
	}
	if payloadName(themeName) {
		dirs = append(dirs, "themes/"+themeName)
	}
	ref := bundle.ReferencePayloadFS()
	ctx := context.Background()
	for _, dir := range dirs {
		// A theme or shape the binary does not ship has nothing here to follow.
		_ = fs.WalkDir(ref, core+"/"+dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel := strings.TrimPrefix(p, core+"/")
			data, gerr := site.Store().Get(ctx, ".polis/bundles/"+core+"/"+rel)
			if gerr != nil {
				fmt.Fprintf(h, "f\x00%s\x00absent\x01", rel)
				return nil
			}
			sum := sha256.Sum256(data)
			fmt.Fprintf(h, "f\x00%s\x00%x\x01", rel, sum)
			return nil
		})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// payloadName is a shape or theme name that names one directory of the
// payload, and nothing above or beside it.
func payloadName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\")
}

// RenderedAgainst is the payload digest a site's pages were last fully
// rendered against, and whether a record exists.
func RenderedAgainst(site storage.Site) (string, bool) {
	data, err := site.Store().Get(context.Background(), RenderedAgainstKey)
	if err != nil {
		return "", false
	}
	var rec renderedAgainst
	if json.Unmarshal(data, &rec) != nil || rec.Payload == "" {
		return "", false
	}
	return rec.Payload, true
}

// RecordRenderedAgainst records that a site's pages were fully rendered
// against the payload with this digest. Write it only after a full render
// succeeds, with the digest taken BEFORE that render began: a payload that
// changed while the render ran then reads as owed, never as done.
func RecordRenderedAgainst(site storage.Site, digest string) error {
	data, err := json.Marshal(renderedAgainst{Payload: digest})
	if err != nil {
		return err
	}
	return site.Store().Put(context.Background(), RenderedAgainstKey, data)
}

// RenderOwed reports whether a site's pages are behind the payload it has
// installed: no record of a full render, or one against another payload.
func RenderOwed(site storage.Site) bool {
	rec, ok := RenderedAgainst(site)
	return !ok || rec != PayloadDigest(site)
}

// Package opentype supplies OpenType services for retained typography rendering.
// A single [Services] implements render.GlyphOrderer, render.Backend and
// font.IdentityProvider; use only the capabilities your output needs.
//
// [Services.VisualPermutation] orders retained glyphs without font parsing or
// outline extraction, as needed by render.BuildFragmentResult. Outline proofs
// additionally use [Services.Outline] and [Services.Identify], which require a
// font.ResourceFace holding immutable bytes and matching identity. No concrete
// glyphing adapter is required and original font files are never reopened.
//
// Construct with [New] or use a nonnil pointer to a zero-value Services. Methods
// are concurrency-safe, but a service must not be copied after use. Font
// discovery, loading, shaping, page composition and serialization are external.
package opentype

import (
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/npillmayer/khipu/contracts"
	"github.com/npillmayer/opentype/otshape"
	fontmeta "github.com/npillmayer/typography/font"
	"github.com/npillmayer/typography/fontresource"
	"github.com/npillmayer/typography/render"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/bidi"
)

// Services owns an outline-parser cache for one rendering session. Use New or
// a nonnil pointer to a zero-value Services struct, such as &Services{} or
// new(Services). A nil *Services is not supported. Do not copy after use.
// Methods are concurrency-safe.
// Releasing the service releases its cache; no global state or file I/O is used.
// Ordering alone does not initialize the outline or identity caches. Borrowed
// faces and resource metadata must remain stable during calls.
type Services struct {
	mu         sync.Mutex
	fonts      map[string]*sfnt.Font
	identities map[*fontresource.Resource]fontmeta.Info
}

// New creates independent rendering services with empty caches. It performs no
// file I/O, font parsing or shaper initialization. Reuse the pointer across
// fragments to share the outline parser cache.
func New() *Services { return &Services{} }

// Identify validates a font.ResourceFace against its retained resource and returns
// detached font.Info, including a copied Warnings slice. It performs no font
// parsing, file loading or metric queries. Immutable resource identity is checked
// once per service; face metadata is checked on each call. Missing capabilities,
// nil faces/resources or inconsistent identity return an error.
func (s *Services) Identify(value contracts.FontFace) (fontmeta.Info, error) {
	if s == nil {
		return fontmeta.Info{}, fmt.Errorf("nil rendering service")
	}
	f, ok := value.(fontmeta.ResourceFace)
	if !ok {
		return fontmeta.Identify(value)
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan, reflect.Interface:
		if v.IsNil() {
			return fontmeta.Identify(value)
		}
	}
	r := f.Resource()
	if r == nil {
		return fontmeta.Identify(value)
	}
	i := f.Info()
	s.mu.Lock()
	defer s.mu.Unlock()
	expected, found := s.identities[r]
	if !found {
		var err error
		expected, err = fontmeta.Identify(value)
		if err != nil {
			return fontmeta.Info{}, err
		}
		if s.identities == nil {
			s.identities = make(map[*fontresource.Resource]fontmeta.Info)
		}
		// Immutable resources need hashing only once per rendering session.
		// Keep resource identity only; face labels/warnings are returned afresh.
		s.identities[r] = fontmeta.Info{ResourceID: expected.ResourceID, SHA256: expected.SHA256, Origin: expected.Origin, Path: expected.Path}
	}
	if i.ResourceID != expected.ResourceID || i.SHA256 != expected.SHA256 || i.Origin != expected.Origin || i.Path != expected.Path {
		return fontmeta.Info{}, fmt.Errorf("font identity does not match retained resource")
	}
	i.Warnings = slices.Clone(i.Warnings)
	return i, nil
}

// outline validates identity before looking up the session's parser. Keep parsing
// and glyph queries under the cache lock, and detach segments before returning.
// Failed parses are not installed in the cache, so a failure cannot poison it.
func (s *Services) outline(value contracts.FontFace, gid uint32) (sfnt.Segments, error) {
	if s == nil || gid > 65535 {
		return nil, fmt.Errorf("invalid outline service/glyph")
	}
	info, err := s.Identify(value)
	if err != nil {
		return nil, err
	}
	resource := value.(fontmeta.ResourceFace).Resource()
	// Identity includes provenance; equal bytes with distinct origins stay distinct.
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.fonts[info.ResourceID]
	if f == nil {
		reader := resource.Open()
		data, err := io.ReadAll(reader)
		closeErr := reader.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
		f, err = sfnt.Parse(data)
		if err != nil {
			return nil, fmt.Errorf("outline parser: %w", err)
		}
		if s.fonts == nil {
			s.fonts = make(map[string]*sfnt.Font)
		}
		s.fonts[info.ResourceID] = f
	}
	var buffer sfnt.Buffer
	segments, err := f.LoadGlyph(&buffer, sfnt.GlyphIndex(gid), fixed.I(int(f.UnitsPerEm())), nil)
	if err != nil {
		return nil, fmt.Errorf("outline glyph %d: %w", gid, err)
	}
	return append(sfnt.Segments(nil), segments...), nil
}

// Outline returns a detached SVG path and caller-owned control points in font
// units with downward-positive Y. The consumer applies its retained font scale
// and glyph origin; no size binding or metric queries occur here.
//
// The face must implement font.ResourceFace with matching immutable identity.
// Retained bytes are parsed lazily with sfnt; failed parses are not cached.
// Unsupported resources, invalid glyph IDs and missing capabilities return an
// error. A glyph without contours may return an empty outline successfully.
// Parsing uses this service's own cache and never accesses the glyphing backend
// or its locks. The returned outline remains usable after the service is released.
func (s *Services) Outline(value contracts.FontFace, gid uint32) (render.Outline, error) {
	segments, err := s.outline(value, gid)
	if err != nil {
		return render.Outline{}, err
	}
	var path strings.Builder
	var points []render.Point
	for _, seg := range segments {
		count := 0
		switch seg.Op {
		case sfnt.SegmentOpMoveTo:
			path.WriteString("M")
			count = 1
		case sfnt.SegmentOpLineTo:
			path.WriteString("L")
			count = 1
		case sfnt.SegmentOpQuadTo:
			path.WriteString("Q")
			count = 2
		case sfnt.SegmentOpCubeTo:
			path.WriteString("C")
			count = 3
		default:
			return render.Outline{}, fmt.Errorf("unsupported outline operation")
		}
		for a := 0; a < count; a++ {
			px, py := float64(seg.Args[a].X)/64, float64(seg.Args[a].Y)/64
			fmt.Fprintf(&path, "%.6g %.6g ", px, py)
			points = append(points, render.Point{X: px, Y: py})
		}
	}
	return render.Outline{Path: path.String(), Points: points}, nil
}

// VisualOrder converts a complete directional text piece from logical to physical
// order in place and returns the same slice. Direction must match shaping:
// bidi.LeftToRight leaves records unchanged, bidi.RightToLeft reverses them,
// including records sharing an anchor. Advances and offsets are unchanged.
// Invalid directions return nil and an error without modifying input.
//
// The glyph slice must be caller-owned; never pass shared frozen storage or
// reorder the containing knots. Apply once per selected directional piece, not
// independently to arbitrary streaming chunks. No fonts or outlines are needed.
func (*Services) VisualOrder(g []contracts.ShapedGlyph, d bidi.Direction) ([]contracts.ShapedGlyph, error) {
	return otshape.VisualOrder(g, d, true)
}

// VisualPermutation orders logical ordinals using the same OpenType helper as
// VisualOrder. It leaves glyph records untouched and needs no font or outlines.
// The returned caller-owned permutation contains every input index once: identity
// for bidi.LeftToRight, reversed for bidi.RightToLeft. Other directions return nil
// and an error. Input is neither mutated nor retained; ordering does not initialize
// caches or resolve bidi levels. Use this with render.BuildFragmentResult.
func (*Services) VisualPermutation(g []contracts.ShapedGlyph, d bidi.Direction) ([]int, error) {
	order := make([]int, len(g))
	for i := range order {
		order[i] = i
	}
	return otshape.VisualOrder(order, d, true)
}

var _ fontmeta.IdentityProvider = (*Services)(nil)
var _ render.Backend = (*Services)(nil)
var _ render.GlyphOrderer = (*Services)(nil)

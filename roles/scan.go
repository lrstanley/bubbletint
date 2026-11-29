// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package roles

import (
	"errors"
	"fmt"
	"image/color"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// ErrScan is returned, wrapped, by [Fitted.Scan] for a struct it can't fill:
// one that isn't a pointer to a struct, or one whose role tags don't parse.
var ErrScan = errors.New("roles: scan")

// Scan fills dst, a pointer to a struct, with the palette's colors, by each
// field's role tag. A package that draws with roles' colors can declare its
// own palette struct and be filled by roles, with nothing imported either
// way.
//
// A field to fill is a swatch: a struct with a Color field of type
// [color.Color] and an Attr field of an unsigned integer type, whose bits are
// [Attr]'s. A swatch holds exactly what [Fitted.Text] or [Fitted.Fill] would
// draw the role with.
//
// The tags:
//
//   - A swatch's tag is a role, as [Role.String] names it, with its states
//     after colons: "muted", "danger-soft", "control:hover". Text, marks and
//     tones are as text, as [Fitted.Text] draws them. Surfaces, soft fills
//     and roles in a state are as fills, as [Fitted.Fill] draws them.
//   - "ground" is the fill everything is drawn on, and "ground:hover" that
//     fill under the pointer. A state the ground is already in is the ground
//     itself: "ground:selected" on a selected row is the row.
//   - "@" and a role draws on that role's fill, as [Fitted.On] does:
//     "fg@danger" is body text on a danger fill, "ground@danger" the fill
//     itself, and "fg@ground:hover" body text on the ground under the
//     pointer. Each "@" is drawn on the one after it.
//   - A struct field's tag "@raised" draws everything in it on that role's
//     fill. A tag "danger" stands for "$" in everything in it, so its
//     "$-soft" is "danger-soft". Both together are "danger@raised".
//   - "-" skips the field, as does having no tag on an unexported field.
//
// Unknown roles and states, and exported fields with no tag, are errors, so
// a typo doesn't leave a color unset. The roles an app adds with [Define]
// are known by their names, once defined.
//
// A struct type is parsed once, so filling another of the same type is
// cheap. On a palette that hasn't drawn on a surface yet, each "@" fits a
// palette for that surface, as [Fitted.On] does.
func (f *Fitted) Scan(dst any) error {
	v := reflect.ValueOf(dst)
	if v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("%w: want a non-nil pointer to a struct, not %T", ErrScan, dst)
	}
	pl, err := planFor(v.Elem().Type())
	if err != nil {
		return err
	}
	v = v.Elem()
	grounds := make([]*Fitted, len(pl.scopes))
	grounds[0] = f
	for i, s := range pl.scopes[1:] {
		grounds[i+1] = s.q.on(grounds[s.parent])
	}
	for _, op := range pl.ops {
		c, a := op.q.resolve(grounds[op.scope])
		sw := v.FieldByIndex(op.index)
		if c == nil {
			sw.Field(op.color).SetZero()
		} else {
			sw.Field(op.color).Set(reflect.ValueOf(c))
		}
		sw.Field(op.attr).SetUint(uint64(a))
	}
	return nil
}

// query is one role in a tag: a role, or the ground, in some states.
type query struct {
	role   Role
	ground bool
	state  State
}

// target is the role q names in g, and the palette it's drawn from there:
// the ground in another state is drawn from the palette it was entered from.
func (q query) target(g *Fitted) (*Fitted, Role) {
	if !q.ground {
		return g, q.role.In(q.state)
	}
	r := g.p.ground.In(q.state)
	if r == g.p.ground || g.parent == nil {
		return g, r
	}
	return g.parent, r
}

// resolve is q's color and attributes in g, as a swatch holds them.
func (q query) resolve(g *Fitted) (color.Color, Attr) {
	from, r := q.target(g)
	if k := r.Kind(); !q.ground && r&stateMask == 0 && (k == KindText || k == KindTone) {
		return from.text(r)
	}
	s := from.fillFor(r)
	return s.c, s.a
}

// on is the palette for drawing on q's fill, from g.
func (q query) on(g *Fitted) *Fitted {
	from, r := q.target(g)
	return from.On(r)
}

// plan is how to fill one struct type: the grounds it draws on, each from
// the one before it, and every color to set.
type plan struct {
	scopes []scope
	ops    []op
}

type scope struct {
	parent int // index into plan.scopes, or -1 for the palette Scan was called on
	q      query
}

type op struct {
	index       []int // the swatch, from the root struct
	color, attr int   // the swatch's fields
	scope       int   // index into plan.scopes
	q           query
}

var plans sync.Map // by reflect.Type

func planFor(t reflect.Type) (*plan, error) {
	if v, ok := plans.Load(t); ok {
		pl, _ := v.(*plan)
		return pl, nil
	}
	b := planner{pl: &plan{scopes: []scope{{parent: -1}}}, seen: map[scope]int{}}
	root := t.Name()
	if root == "" {
		root = "struct"
	}
	if err := b.walk(t, nil, 0, "", root); err != nil {
		// Not stored: a role it names may be defined later.
		return nil, err
	}
	v, _ := plans.LoadOrStore(t, b.pl)
	pl, _ := v.(*plan)
	return pl, nil
}

type planner struct {
	pl   *plan
	seen map[scope]int
}

var colorType = reflect.TypeFor[color.Color]()

// swatchOf reports where a swatch type keeps its color and attributes. Only
// its own fields count: one promoted from an embedded struct may sit behind a
// nil pointer.
func swatchOf(t reflect.Type) (c, a int, ok bool) {
	if t.Kind() != reflect.Struct {
		return 0, 0, false
	}
	cf, okc := t.FieldByName("Color")
	af, oka := t.FieldByName("Attr")
	if !okc || !oka || len(cf.Index) != 1 || len(af.Index) != 1 || cf.Type != colorType {
		return 0, 0, false
	}
	switch af.Type.Kind() { //nolint:exhaustive // only unsigned integers hold the bits
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		return cf.Index[0], af.Index[0], true
	}
	return 0, 0, false
}

func (b *planner) walk(t reflect.Type, index []int, sc int, dollar, path string) error {
	for i := range t.NumField() {
		sf := t.Field(i)
		name := path + "." + sf.Name
		tag, tagged := sf.Tag.Lookup("role")
		switch {
		case tag == "-":
			continue
		case !sf.IsExported():
			if tagged {
				return fmt.Errorf("%w: %s: an unexported field can't be filled", ErrScan, name)
			}
			continue
		case !tagged:
			return fmt.Errorf("%w: %s has no role tag", ErrScan, name)
		}
		idx := append(slices.Clip(index), i)
		if dollar != "" {
			tag = strings.ReplaceAll(tag, "$", dollar)
		}
		head, scopes, on := strings.Cut(tag, "@")
		fsc := sc
		if on {
			var serr error
			if fsc, serr = b.scopes(sc, scopes); serr != nil {
				return fmt.Errorf("%w: %s: %w", ErrScan, name, serr)
			}
		}
		if c, a, ok := swatchOf(sf.Type); ok {
			q, qerr := parseQuery(head)
			if qerr != nil {
				return fmt.Errorf("%w: %s: %w", ErrScan, name, qerr)
			}
			b.pl.ops = append(b.pl.ops, op{index: idx, color: c, attr: a, scope: fsc, q: q})
			continue
		}
		if sf.Type.Kind() != reflect.Struct {
			return fmt.Errorf("%w: %s: a %s is neither a swatch nor a struct of them", ErrScan, name, sf.Type)
		}
		d := dollar
		if head != "" {
			if _, rerr := parseRole(head); rerr != nil {
				return fmt.Errorf("%w: %s: %w", ErrScan, name, rerr)
			}
			d = head
		}
		if err := b.walk(sf.Type, idx, fsc, d, name); err != nil {
			return err
		}
	}
	return nil
}

// scopes adds the grounds in s, a tag's part after its first "@", drawn on
// sc, and returns the innermost.
func (b *planner) scopes(sc int, s string) (int, error) {
	for _, part := range slices.Backward(strings.Split(s, "@")) {
		q, err := parseQuery(part)
		if err != nil {
			return 0, err
		}
		key := scope{parent: sc, q: q}
		n, ok := b.seen[key]
		if !ok {
			n = len(b.pl.scopes)
			b.pl.scopes = append(b.pl.scopes, key)
			b.seen[key] = n
		}
		sc = n
	}
	return sc, nil
}

func parseQuery(s string) (query, error) {
	name, states, inState := strings.Cut(s, ":")
	var q query
	if name == "ground" {
		q.ground = true
	} else {
		r, err := parseRole(name)
		if err != nil {
			return q, err
		}
		q.role = r
	}
	if inState {
		for st := range strings.SplitSeq(states, ":") {
			i := slices.Index(stateNames[:], st)
			if i < 0 {
				return q, fmt.Errorf("unknown state %q in %q", st, s)
			}
			q.state |= 1 << i
		}
	}
	if q.state&StateHover != 0 && q.state&StatePressed != 0 {
		return q, fmt.Errorf("%q: hover and pressed don't combine", s)
	}
	return q, nil
}

// parseRole is the role named name at rest: a core role, a tone's soft
// fill, or a role defined so far.
func parseRole(name string) (Role, error) {
	if i := slices.Index(coreNames[:], name); i >= 0 {
		return Role(i), nil //nolint:gosec // bounded by numCore
	}
	if base, ok := strings.CutSuffix(name, "-soft"); ok {
		if i := slices.Index(coreNames[:], base); i >= 0 && Role(i).IsTone() { //nolint:gosec // bounded by numCore
			return Role(i).Soft(), nil //nolint:gosec // bounded by numCore
		}
	}
	for i, s := range defined() {
		if s.Name == name {
			return firstDefined + Role(i), nil //nolint:gosec // bounded by maxRoles
		}
	}
	if name == "" {
		return 0, errors.New("empty role")
	}
	return 0, fmt.Errorf("unknown role %q", name)
}

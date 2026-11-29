// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package roles

import (
	"errors"
	"image/color"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	tint "github.com/lrstanley/bubbletint/v2"
)

// The palette below is laid out as a package that can't import roles would
// lay out its own, with its own swatch and attribute types.

type scanAttr uint8

type scanSwatch struct {
	Color color.Color
	Attr  scanAttr
}

type scanTone struct {
	Text       scanSwatch `role:"$"`
	Fill       scanSwatch `role:"ground@$"`
	FillHover  scanSwatch `role:"$:hover"`
	FillActive scanSwatch `role:"$:pressed"`
	OnFill     scanSwatch `role:"fg@$"`
	Soft       scanSwatch `role:"$-soft"`
	SoftHover  scanSwatch `role:"$-soft:hover"`
	SoftActive scanSwatch `role:"$-soft:pressed"`
	OnSoft     scanSwatch `role:"$@$-soft"`
}

type scanGround struct {
	Fill     scanSwatch `role:"ground"`
	Hover    scanSwatch `role:"ground:hover"`
	Active   scanSwatch `role:"ground:pressed"`
	Selected scanSwatch `role:"ground:selected"`

	Text       scanSwatch `role:"fg"`
	Muted      scanSwatch `role:"muted"`
	Subtle     scanSwatch `role:"subtle"`
	Line       scanSwatch `role:"border"`
	LineStrong scanSwatch `role:"border-strong"`

	Control       scanSwatch `role:"control"`
	ControlHover  scanSwatch `role:"control:hover"`
	ControlActive scanSwatch `role:"control:pressed"`
	OnControl     scanSwatch `role:"fg@control"`
	Inset         scanSwatch `role:"sunken"`

	Neutral   scanTone `role:"neutral"`
	Primary   scanTone `role:"accent"`
	Secondary scanTone `role:"accent2"`
	Info      scanTone `role:"info"`
	Success   scanTone `role:"success"`
	Warning   scanTone `role:"warning"`
	Danger    scanTone `role:"danger"`
}

type scanPalette struct {
	Dark bool `role:"-"`

	Background  scanGround `role:"@bg"`
	Surface     scanGround `role:"@surface"`
	Raised      scanGround `role:"@raised"`
	Overlay     scanGround `role:"@overlay"`
	Inset       scanGround `role:"@sunken"`
	SelectedRow scanGround `role:"@bg:selected"`
}

func (p *scanPalette) grounds() map[Role]*scanGround {
	return map[Role]*scanGround{ //nolint:exhaustive // the grounds a palette draws on
		Bg: &p.Background, Surface: &p.Surface, Raised: &p.Raised, Overlay: &p.Overlay,
		Sunken: &p.Inset, Bg.Selected(): &p.SelectedRow,
	}
}

func (g *scanGround) tones() map[Role]*scanTone {
	return map[Role]*scanTone{ //nolint:exhaustive // the tones a ground draws
		Neutral: &g.Neutral, Accent: &g.Primary, Accent2: &g.Secondary, Info: &g.Info,
		Success: &g.Success, Warning: &g.Warning, Danger: &g.Danger,
	}
}

func (s scanSwatch) asFill() fill { return fill{c: s.Color, a: Attr(s.Attr)} }

// draw is how a package drawing with swatches draws text on a fill.
func draw(fillSw, text *scanSwatch) string {
	st := lipgloss.NewStyle()
	if fillSw != nil {
		if fillSw.Color != nil {
			st = st.Background(fillSw.Color)
		}
		st = Attr(fillSw.Attr).Apply(st)
	}
	if text.Color != nil {
		st = st.Foreground(text.Color)
	}
	return Attr(text.Attr).Apply(st).Render("x")
}

var scanTargets = []Target{
	{Profile: colorprofile.TrueColor},
	{Profile: colorprofile.ANSI256},
	{Profile: colorprofile.ANSI},
	{Profile: colorprofile.ASCII},
	{Profile: colorprofile.ANSI256, Unpainted: true},
}

// TestScanParity checks that every swatch Scan fills holds what roles
// itself draws: text as Text draws it, fills as Fill draws them, and text on
// a fill as Fill draws the pair.
func TestScanParity(t *testing.T) {
	t.Parallel()
	for _, tn := range []*tint.Tint{tint.TintTokyoNight, tint.TintDracula, tint.TintAtomOneLight} {
		for _, tg := range scanTargets {
			f := Derive(tn).Fit(tg)
			var p scanPalette
			if err := f.Scan(&p); err != nil {
				t.Fatal(err)
			}
			name := tn.ID + "/" + tg.Profile.String()
			if tg.Unpainted {
				name += "/unpainted"
			}
			for gr, sg := range p.grounds() {
				checkGround(t, name+"/"+gr.String(), f, gr, sg)
			}
		}
	}
}

func checkGround(t *testing.T, name string, f *Fitted, gr Role, sg *scanGround) {
	t.Helper()
	g := f.On(gr)
	fills := func(what string, got scanSwatch, want fill) {
		t.Helper()
		if got.asFill() != (fill{c: want.c, a: want.a}) {
			t.Errorf("%s: %s = %+v, want %+v", name, what, got, want)
		}
	}
	texts := func(what string, got scanSwatch, r Role) {
		t.Helper()
		if want := g.Text(r).Render("x"); draw(nil, &got) != want {
			t.Errorf("%s: %s draws %q, want %q", name, what, draw(nil, &got), want)
		}
	}
	pairs := func(what string, fl, text scanSwatch, want lipgloss.Style) {
		t.Helper()
		if got, want := draw(&fl, &text), want.Render("x"); got != want {
			t.Errorf("%s: %s draws %q, want %q", name, what, got, want)
		}
	}

	fills("ground", sg.Fill, g.ground)
	fills("ground:hover", sg.Hover, f.On(gr.Hover()).ground)
	fills("ground:pressed", sg.Active, f.On(gr.Pressed()).ground)
	fills("ground:selected", sg.Selected, f.On(gr.Selected()).ground)
	pairs("ground with its text", sg.Fill, sg.Text, f.Fill(gr))

	texts("fg", sg.Text, Fg)
	texts("muted", sg.Muted, Muted)
	texts("subtle", sg.Subtle, Subtle)
	texts("border", sg.Line, Border)
	texts("border-strong", sg.LineStrong, BorderStrong)

	fills("control", sg.Control, g.On(Control).ground)
	fills("control:hover", sg.ControlHover, g.On(Control.Hover()).ground)
	fills("control:pressed", sg.ControlActive, g.On(Control.Pressed()).ground)
	pairs("control with its text", sg.Control, sg.OnControl, g.Fill(Control))
	fills("sunken", sg.Inset, g.On(Sunken).ground)

	for tone, st := range sg.tones() {
		texts(tone.String(), st.Text, tone)
		fills(tone.String()+" fill", st.Fill, g.On(tone).ground)
		fills(tone.String()+":hover", st.FillHover, g.On(tone.Hover()).ground)
		fills(tone.String()+":pressed", st.FillActive, g.On(tone.Pressed()).ground)
		pairs(tone.String()+" fill with its text", st.Fill, st.OnFill, g.Fill(tone))
		fills(tone.String()+"-soft", st.Soft, g.On(tone.Soft()).ground)
		fills(tone.String()+"-soft:hover", st.SoftHover, g.On(tone.Soft().Hover()).ground)
		fills(tone.String()+"-soft:pressed", st.SoftActive, g.On(tone.Soft().Pressed()).ground)
		pairs(tone.String()+"-soft with its text", st.Soft, st.OnSoft, g.Fill(tone.Soft()))
	}
}

// TestScanReceiver checks that Scan on a palette for a surface draws on that
// surface, and that a layer is the same from anywhere.
func TestScanReceiver(t *testing.T) {
	t.Parallel()
	f := Derive(tint.TintTokyoNight).Fit(Target{Profile: colorprofile.ANSI256})
	var from, on struct {
		Here        scanGround `role:"@ground"`
		Layer       scanGround `role:"@raised"`
		RaisedHover scanSwatch `role:"raised:hover"`
	}
	if err := f.Scan(&from); err != nil {
		t.Fatal(err)
	}
	if err := f.On(Danger).Scan(&on); err != nil {
		t.Fatal(err)
	}
	if from.Layer != on.Layer {
		t.Error("a layer differs when scanned from a danger fill")
	}
	if w := f.On(Raised.Hover()).ground; on.RaisedHover.asFill() != (fill{c: w.c, a: w.a}) {
		t.Errorf("raised:hover on a danger fill = %+v, want %+v, as from anywhere", on.RaisedHover, w)
	}
	checkGround(t, "on danger", f.On(Danger), Danger, &on.Here)
}

func TestScanTags(t *testing.T) {
	t.Parallel()
	f := Derive(tint.TintTokyoNight).Fit(Target{Profile: colorprofile.TrueColor})

	var ok struct {
		Shadow     scanSwatch `role:"test-shadow"`
		Hint       scanSwatch `role:"test-hint@raised"`
		RowText    scanSwatch `role:"fg@ground:selected:hover"`
		DangerOnOk scanSwatch `role:"danger@success@raised"`
		Skipped    int        `role:"-"`
		unexported int
		// Promoted swatch fields aren't a swatch's own, so this is a group
		// with nothing to fill, not a swatch behind a nil pointer.
		Promoted struct{ *scanSwatch } `role:"fg"`
	}
	if err := f.Scan(&ok); err != nil {
		t.Fatal(err)
	}
	if ok.Shadow.Color != f.Color(testShadow) {
		t.Errorf("a defined role isn't scanned by name")
	}
	if ok.Hint.Color != f.On(Raised).Color(testHint) {
		t.Errorf("a defined text role on a dialog isn't the dialog's")
	}
	if ok.RowText.Color != f.On(Bg.Selected().Hover()).Color(Fg) {
		t.Errorf("text on the ground in a state isn't drawn on that state")
	}
	if ok.DangerOnOk.Color != f.On(Raised).On(Success).Color(Danger) {
		t.Errorf("each @ isn't drawn on the one after it")
	}
	_ = ok.unexported

	bad := []struct {
		name string
		dst  any
	}{
		{"not a pointer", scanPalette{}},
		{"nil", (*scanPalette)(nil)},
		{"unknown role", &struct {
			A scanSwatch `role:"mutd"`
		}{}},
		{"unknown state", &struct {
			A scanSwatch `role:"control:hovered"`
		}{}},
		{"hover and pressed", &struct {
			A scanSwatch `role:"control:hover:pressed"`
		}{}},
		{"dangling @", &struct {
			A scanSwatch `role:"fg@"`
		}{}},
		{"dangling :", &struct {
			A scanSwatch `role:"control:"`
		}{}},
		{"unknown ground", &struct {
			A scanSwatch `role:"fg@dialog"`
		}{}},
		{"soft of a surface", &struct {
			A scanSwatch `role:"raised-soft"`
		}{}},
		{"untagged", &struct {
			A scanSwatch
		}{}},
		{"unknown $", &struct {
			T scanTone `role:"dangr"`
		}{}},
		{"not a swatch", &struct {
			A string `role:"fg"`
		}{}},
		{"attr not unsigned", &struct {
			A struct {
				Color color.Color
				Attr  int
			} `role:"fg"`
		}{}},
		{"tagged unexported", &struct {
			a scanSwatch `role:"fg"`
		}{}},
	}
	for _, tt := range bad {
		if err := f.Scan(tt.dst); !errors.Is(err, ErrScan) {
			t.Errorf("%s: got %v, want ErrScan", tt.name, err)
		} else {
			t.Logf("%s: %v", tt.name, err)
		}
	}
}

// BenchmarkScan256 fills a palette from one that's drawn on every surface
// already, as a theme does each time it's filled after the first.
func BenchmarkScan256(b *testing.B) {
	f := Derive(tint.TintTokyoNight).Fit(Target{Profile: colorprofile.ANSI256})
	var p scanPalette
	if err := f.Scan(&p); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		_ = f.Scan(&p)
	}
}

// BenchmarkScanFresh256 fills a palette from a newly fitted one, as a theme
// does once per tint.
func BenchmarkScanFresh256(b *testing.B) {
	pal := Derive(tint.TintTokyoNight)
	var p scanPalette
	for b.Loop() {
		if err := pal.Fit(Target{Profile: colorprofile.ANSI256}).Scan(&p); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkScanLerpFrame256 is a crossfade's frame, filled into a palette:
// mix, fit, and every swatch.
func BenchmarkScanLerpFrame256(b *testing.B) {
	tg := Target{Profile: colorprofile.ANSI256}
	from, to := Derive(tint.TintTokyoNight).Fit(tg), Derive(tint.TintDracula).Fit(tg)
	var p scanPalette
	for b.Loop() {
		if err := Lerp(from, to, 0.5).Scan(&p); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkScanLerpFrameTrue is BenchmarkScanLerpFrame256 in true color.
func BenchmarkScanLerpFrameTrue(b *testing.B) {
	tg := Target{Profile: colorprofile.TrueColor}
	from, to := Derive(tint.TintTokyoNight).Fit(tg), Derive(tint.TintDracula).Fit(tg)
	var p scanPalette
	for b.Loop() {
		if err := Lerp(from, to, 0.5).Scan(&p); err != nil {
			b.Fatal(err)
		}
	}
}

// TestScanGroundMarks checks that text on a ground marked by an attribute
// carries the mark, so text drawn on its own doesn't break the fill: with no
// color, everything on the selected row is reversed.
func TestScanGroundMarks(t *testing.T) {
	t.Parallel()
	var p scanPalette
	if err := Derive(tint.TintTokyoNight).Fit(Target{Profile: colorprofile.ASCII}).Scan(&p); err != nil {
		t.Fatal(err)
	}
	g := &p.SelectedRow
	for name, s := range map[string]scanSwatch{
		"fg": g.Text, "muted": g.Muted, "subtle": g.Subtle, "border": g.Line, "danger": g.Danger.Text,
	} {
		if Attr(s.Attr)&Reverse == 0 {
			t.Errorf("%s on the selected row is %v, want it reversed", name, Attr(s.Attr))
		}
	}
}

// TestScanGroundIsReceiver checks that "ground", and a state its ground is
// already in, draw on the receiver itself, even one its parent never drew on,
// fitted from [Palette.On], rather than on a palette fitted again.
func TestScanGroundIsReceiver(t *testing.T) {
	t.Parallel()
	g := Derive(tint.TintTokyoNight).On(Bg.Selected()).Fit(Target{Profile: colorprofile.ANSI256})
	for _, q := range []query{{ground: true}, {ground: true, state: StateSelected}} {
		if on := q.on(g); on != g {
			t.Errorf("ground in %v draws on another palette, not the receiver", q.state)
		}
	}
}

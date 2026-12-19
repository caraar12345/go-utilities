package main

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	assPlayResX = 1920
	assPlayResY = 1080
)

// ConvertToASS converts a parsed VTTFile to an ASS (Advanced SubStation Alpha) document.
func ConvertToASS(vtt *VTTFile) ([]byte, error) {
	var buf bytes.Buffer

	// [Script Info]
	buf.WriteString("[Script Info]\n")
	buf.WriteString("; Converted from WebVTT\n")
	buf.WriteString("ScriptType: v4.00+\n")
	buf.WriteString(fmt.Sprintf("PlayResX: %d\n", assPlayResX))
	buf.WriteString(fmt.Sprintf("PlayResY: %d\n", assPlayResY))
	buf.WriteString("WrapStyle: 0\n")
	buf.WriteString("ScaledBorderAndShadow: yes\n")
	for _, note := range vtt.Notes {
		for _, line := range strings.Split(note, "\n") {
			buf.WriteString("; " + line + "\n")
		}
	}
	buf.WriteString("\n")

	// [V4+ Styles]
	buf.WriteString("[V4+ Styles]\n")
	buf.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")

	writeASSStyle(&buf, "Default", "&H00FFFFFF&", false, false)

	voices := make([]string, 0, len(vtt.Styles))
	for v := range vtt.Styles {
		voices = append(voices, v)
	}
	sort.Strings(voices)
	for _, voice := range voices {
		style := vtt.Styles[voice]
		writeASSStyle(&buf, voice, rgbToASS(style.Color), style.Bold, style.Italic)
	}
	buf.WriteString("\n")

	// [Events]
	buf.WriteString("[Events]\n")
	buf.WriteString("Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")

	for _, cue := range vtt.Cues {
		start := formatDurationASS(cue.Start)
		end := formatDurationASS(cue.End)

		dominant := dominantVoice(cue.Nodes, vtt.Styles)
		styleName := "Default"
		if dominant != "" {
			if _, ok := vtt.Styles[dominant]; ok {
				styleName = dominant
			}
		}

		text := renderNodesASS(cue.Nodes, dominant, vtt.Styles, vtt.Classes, cue.Settings)
		fmt.Fprintf(&buf, "Dialogue: 0,%s,%s,%s,,0,0,0,,%s\n", start, end, styleName, text)
	}

	return buf.Bytes(), nil
}

// writeASSStyle writes one Style line. All styles use the same font/border defaults;
// only colour, bold, and italic vary.
func writeASSStyle(buf *bytes.Buffer, name, primaryColour string, bold, italic bool) {
	boldVal := 0
	if bold {
		boldVal = -1
	}
	italicVal := 0
	if italic {
		italicVal = -1
	}
	// Format: Name,Fontname,Fontsize,PrimaryColour,SecondaryColour,OutlineColour,BackColour,
	//         Bold,Italic,Underline,StrikeOut,ScaleX,ScaleY,Spacing,Angle,
	//         BorderStyle,Outline,Shadow,Alignment,MarginL,MarginR,MarginV,Encoding
	fmt.Fprintf(buf,
		"Style: %s,Arial,48,%s,&H000000FF&,&H00000000&,&H80000000&,%d,%d,0,0,100,100,0,0,1,2,0,2,10,10,30,1\n",
		name, primaryColour, boldVal, italicVal,
	)
}

// dominantVoice picks the voice used as the Dialogue line's style: the top-level
// voice tag carrying the most text, preferring voices whose style isn't bold
// (bold voices are typically speaker labels), with ties going to the first.
// This stops a short label such as `<v ID>SAM:</v>` from styling the whole
// line, which matters for players with limited inline-override support.
func dominantVoice(nodes []Node, styles map[string]CueStyle) string {
	best, bestLen := "", -1
	lengths := map[string]int{}
	var order []string
	for _, n := range nodes {
		if tn, ok := n.(*TagNode); ok && tn.Tag == "v" {
			if _, seen := lengths[tn.Voice]; !seen {
				order = append(order, tn.Voice)
			}
			lengths[tn.Voice] += textLen(tn.Children)
		}
	}
	for _, wantBold := range []bool{false, true} {
		for _, v := range order {
			if styles[v].Bold == wantBold && lengths[v] > bestLen {
				best, bestLen = v, lengths[v]
			}
		}
		if best != "" {
			return best
		}
	}
	return best
}

// textLen counts the visible (non-whitespace) characters under a node list.
func textLen(nodes []Node) int {
	total := 0
	for _, n := range nodes {
		switch t := n.(type) {
		case *TextNode:
			total += len(strings.Join(strings.Fields(t.Text), ""))
		case *TagNode:
			total += textLen(t.Children)
		}
	}
	return total
}

// renderNodesASS produces the ASS Text field for a cue, including any leading
// positioning/alignment override block derived from cue settings.
//
// The cue tree is first flattened into styled runs (collectRunsASS), then
// written out with an override block only where the formatting changes
// between consecutive runs. This mirrors WebVTT's cascade (text outside any
// <v> is unstyled, each voice has its own style, <c>/<b>/<i>/<u> layer on
// top) without the redundant open/close pairs a nested walk would produce.
func renderNodesASS(nodes []Node, dominant string, styles, classes map[string]CueStyle, settings CueSettings) string {
	var b strings.Builder

	if pre := cueSettingsOverride(settings); pre != "" {
		b.WriteString(pre)
	}

	// The Dialogue line's style is the dominant voice (or Default).
	line := formatState{color: lineStyleColor(dominant, styles)}
	if st, ok := styles[dominant]; ok {
		line.bold = st.Bold
		line.italic = st.Italic
	}

	var runs []styledRun
	collectRunsASS(&runs, nodes, styles, classes, formatState{color: line.color}, false)

	cur := line
	for _, r := range runs {
		// Whitespace (spaces, line breaks) looks the same in any style, so it
		// never forces an override; it rides along with the current state.
		if strings.TrimSpace(r.text) != "" {
			b.WriteString(diffOverride(cur, r.state))
			cur = r.state
		}
		b.WriteString(escapeASSText(r.text))
	}
	return b.String()
}

// formatState is the effective formatting of a run of cue text.
type formatState struct {
	color     string // ASS primary colour, e.g. "&H00FFFFFF&"
	bold      bool   // effective bold (voice/class style or <b>)
	italic    bool   // effective italic (voice/class style or <i>)
	underline bool   // <u>
	// tagBold/tagItalic record explicit <b>/<i> ancestors. A voice span
	// replaces bold/italic from styles but must keep these.
	tagBold   bool
	tagItalic bool
}

// styledRun is a piece of cue text with the formatting it should render in.
type styledRun struct {
	state formatState
	text  string
}

// cueSettingsOverride renders the ASS override block for the cue's line/position/align
// settings. Returns "" when no override is needed.
func cueSettingsOverride(s CueSettings) string {
	if s.Line < 0 && !s.PositionSet && s.Align == "" {
		return ""
	}

	anH := alignHorizontal(s.Align) // 1=left, 2=centre, 3=right

	if s.Line < 0 {
		// No explicit vertical position: keep the style's MarginV (bottom alignment).
		if s.Align == "" {
			return ""
		}
		return fmt.Sprintf("{\\an%d}", anH) // 1/2/3 — bottom-{left,centre,right}
	}

	// Vertical line is set → anchor at top of text, position at (x, y).
	y := int(s.Line / 100.0 * float64(assPlayResY))
	x := assPlayResX / 2
	if s.PositionSet {
		x = int(s.Position / 100.0 * float64(assPlayResX))
	} else {
		switch anH {
		case 1:
			x = 0
		case 3:
			x = assPlayResX
		}
	}
	// Top-row alignment: 7=top-left, 8=top-centre, 9=top-right.
	an := anH + 6
	// TODO: settings.Size is parsed but not applied — would need \pos + margins.
	return fmt.Sprintf("{\\an%d\\pos(%d,%d)}", an, x, y)
}

func alignHorizontal(a string) int {
	switch strings.ToLower(a) {
	case "start", "left":
		return 1
	case "end", "right":
		return 3
	default:
		return 2
	}
}

// lineStyleColor returns the ASS primary colour for the Dialogue line's style.
func lineStyleColor(dominant string, styles map[string]CueStyle) string {
	if dominant != "" {
		if s, ok := styles[dominant]; ok {
			return rgbToASS(s.Color)
		}
	}
	return "&H00FFFFFF&"
}

// collectRunsASS walks the cue AST, appending each text node with the
// formatting WebVTT would give it. inVoice reports whether the walk is inside
// a <v> span: text outside every voice gets the unstyled default (white,
// regular), as a WebVTT renderer would show it, even when the Dialogue line's
// style is a coloured voice.
func collectRunsASS(runs *[]styledRun, nodes []Node, styles, classes map[string]CueStyle, state formatState, inVoice bool) {
	for _, node := range nodes {
		switch n := node.(type) {
		case *TextNode:
			s := state
			if !inVoice {
				s = voiceState(CueStyle{}, state)
			}
			*runs = append(*runs, styledRun{state: s, text: n.Text})

		case *TagNode:
			inner := state
			switch n.Tag {
			case "v":
				// A voice sets its own colour/bold/italic: sibling voices in
				// one cue don't inherit from each other.
				collectRunsASS(runs, n.Children, styles, classes, voiceState(styles[n.Voice], state), true)
				continue
			case "c":
				if style, ok := mergeClassStyles(n.Classes, classes); ok {
					if style.Color != "" {
						inner.color = rgbToASS(style.Color)
					}
					inner.bold = inner.bold || style.Bold
					inner.italic = inner.italic || style.Italic
				}
			case "i":
				inner.italic, inner.tagItalic = true, true
			case "b":
				inner.bold, inner.tagBold = true, true
			case "u":
				inner.underline = true
			}
			// ruby, rt, lang and unstyled classes pass children through.
			collectRunsASS(runs, n.Children, styles, classes, inner, inVoice)
		}
	}
}

// mergeClassStyles folds the styles for each named class (later wins) into one.
// Returns false if none of the classes have a defined style.
func mergeClassStyles(classNames []string, classes map[string]CueStyle) (CueStyle, bool) {
	var merged CueStyle
	any := false
	for _, name := range classNames {
		s, ok := classes[name]
		if !ok {
			continue
		}
		any = true
		if s.Color != "" {
			merged.Color = s.Color
		}
		if s.Bold {
			merged.Bold = true
		}
		if s.Italic {
			merged.Italic = true
		}
	}
	return merged, any
}

// voiceState returns the formatting for text inside a voice span: the voice's
// own colour (white if it has none), bold and italic, plus any explicit <b>/<i>
// ancestors.
func voiceState(style CueStyle, outer formatState) formatState {
	inner := outer
	inner.color = "&H00FFFFFF&"
	if style.Color != "" {
		inner.color = rgbToASS(style.Color)
	}
	inner.bold = style.Bold || outer.tagBold
	inner.italic = style.Italic || outer.tagItalic
	return inner
}

// diffOverride renders the ASS override block that changes from to to.
// Returns "" when nothing differs.
func diffOverride(from, to formatState) string {
	var o strings.Builder
	if to.color != from.color {
		o.WriteString("\\c" + to.color)
	}
	if to.bold != from.bold {
		o.WriteString(map[bool]string{true: "\\b1", false: "\\b0"}[to.bold])
	}
	if to.italic != from.italic {
		o.WriteString(map[bool]string{true: "\\i1", false: "\\i0"}[to.italic])
	}
	if to.underline != from.underline {
		o.WriteString(map[bool]string{true: "\\u1", false: "\\u0"}[to.underline])
	}
	if o.Len() == 0 {
		return ""
	}
	return "{" + o.String() + "}"
}

// escapeASSText protects cue text from being interpreted as ASS override blocks
// and converts literal newlines to the ASS hard-break sequence.
func escapeASSText(s string) string {
	s = strings.ReplaceAll(s, "{", "\\{")
	s = strings.ReplaceAll(s, "}", "\\}")
	s = strings.ReplaceAll(s, "\n", "\\N")
	return s
}

// rgbToASS converts a CSS hex colour to ASS format (&HAABBGGRR&).
// Accepts #RGB, #RRGGBB, and #RRGGBBAA; anything else falls back to white.
// ASS stores the leading byte as transparency, so CSS alpha AA is inverted.
func rgbToASS(hex string) string {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	hex = strings.ToUpper(hex)
	switch len(hex) {
	case 3:
		// #RGB → #RRGGBB
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		fallthrough
	case 6:
		if !isHex(hex) {
			break
		}
		return "&H00" + hex[4:6] + hex[2:4] + hex[0:2] + "&"
	case 8:
		if !isHex(hex) {
			break
		}
		alpha, err := parseHexByte(hex[6:8])
		if err != nil {
			break
		}
		transparency := 255 - alpha
		return fmt.Sprintf("&H%02X%s%s%s&", transparency, hex[4:6], hex[2:4], hex[0:2])
	}
	return "&H00FFFFFF&" // fallback: white
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func parseHexByte(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%02X", &n)
	return n, err
}

// formatDurationASS formats a time.Duration as ASS timestamp: H:MM:SS.cc (centiseconds).
func formatDurationASS(d time.Duration) string {
	totalMs := d.Milliseconds()
	cs := (totalMs % 1000) / 10
	totalS := totalMs / 1000
	s := totalS % 60
	totalM := totalS / 60
	m := totalM % 60
	h := totalM / 60
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, cs)
}

package main

import (
	"strings"
	"testing"
)

const nameTagVTT = `WEBVTT

STYLE
::cue(v[voice="ID"]) { color: white; font-weight: bold; }
::cue(v[voice="Sam"]) { color: #FFFFFF; }
::cue(v[voice="Adam"]) { color: #FFFF00; }

00:00:01.000 --> 00:00:02.000 line:90%
- <v ID>SAM:</v>
<v Sam><i>Welcome to our game</i></v>

00:00:03.000 --> 00:00:04.000
- <v ID>ADAM:</v> <v Adam>Okay.</v>

00:00:05.000 --> 00:00:06.000
- <v Adam>We're the <u>Seekers</u>,</v>
`

// A bold speaker-name voice must not make the rest of the caption bold, and
// text outside any voice (the "- " dialogue dash) keeps the unstyled default
// colour, as a WebVTT renderer shows it.
func TestASSNameTagNotBold(t *testing.T) {
	vtt, err := ParseVTT(nameTagVTT)
	if err != nil {
		t.Fatal(err)
	}
	out, err := ConvertToASS(vtt)
	if err != nil {
		t.Fatal(err)
	}
	var dialogues []string
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "Dialogue:") {
			dialogues = append(dialogues, l)
		}
	}
	want := []string{
		`Dialogue: 0,0:00:01.00,0:00:02.00,Sam,,0,0,0,,{\an8\pos(960,972)}- {\b1}SAM:\N{\b0\i1}Welcome to our game`,
		`Dialogue: 0,0:00:03.00,0:00:04.00,Adam,,0,0,0,,{\c&H00FFFFFF&}- {\b1}ADAM: {\c&H0000FFFF&\b0}Okay.`,
		`Dialogue: 0,0:00:05.00,0:00:06.00,Adam,,0,0,0,,{\c&H00FFFFFF&}- {\c&H0000FFFF&}We're the {\u1}Seekers{\u0},`,
	}
	if len(dialogues) != len(want) {
		t.Fatalf("got %d dialogues, want %d:\n%s", len(dialogues), len(want), out)
	}
	for i := range want {
		if dialogues[i] != want[i] {
			t.Errorf("dialogue %d:\n got  %s\n want %s", i, dialogues[i], want[i])
		}
	}
}

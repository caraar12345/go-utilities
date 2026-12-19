# vtt2ttml
 
WebVTT subtitle converter. Supports TTML and ASS output.
 
## Build
 
```bash
go build -o vtt2ttml .
```
 
Static Linux build (e.g. to mount into a container):

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o vtt2ttml-linux-amd64 .
```

## Usage
 
```
vtt2ttml [-format ttml|ass] input.vtt [output]
```
 
Format is auto-detected from the output file extension (`.ttml`/`.dfxp` → TTML, `.ass`/`.ssa` → ASS). Falls back to TTML if writing to stdout or the extension is unrecognised. Use `-format` to override.
 
## Code structure
 
| File | Purpose |
|---|---|
| `parser.go` | WebVTT → internal data model (`VTTFile`, `Cue`, `Node` tree) |
| `converter.go` | `VTTFile` → TTML XML |
| `converter_ass.go` | `VTTFile` → ASS text |
| `main.go` | CLI wiring (`flag`, file I/O) |
| `scripts/nebula-vtt-to-sdh-ass.sh` | nebula-sonarr-proxy `post_download.scripts` hook (POSIX sh): each `*.vtt` argument → `<name>.sdh.ass` next to it (`X.en.vtt` → `X.en.sdh.ass`); other arguments (the video) are ignored. Finds the tool via `$VTT2TTML`, then a `vtt2ttml` next to the script, then `$PATH`. Writes to a temp file then renames; exits 1 if any conversion fails. Needs `nebula.save_subtitles: true` in the proxy. |
 
## WebVTT features handled
 
- `STYLE` blocks: `::cue(v[voice="Name"])` rules → per-voice colour and bold
- `NOTE` blocks → preserved as XML comments (TTML) or `; comments` (ASS)
- `<v Name>` voice tags → colour spans referencing named styles
- `<i>`, `<b>`, `<u>` inline formatting
- `<c.class>`, `<ruby>`, `<rt>`, `<lang>` → children passed through, tags dropped
- `line:X%` cue setting → vertical region (TTML) or `\an8\pos` override (ASS)
- `position:`, `size:`, `align:` cue settings parsed (TTML only; ASS ignores size/align)
- HTML entities: `&amp;`, `&lt;`, `&gt;`, `&nbsp;`, `&apos;`, `&quot;`, `&#NNN;`, `&#xNNN;`
- Both `HH:MM:SS.mmm` and `MM:SS.mmm` timestamp formats
 
## TTML output notes
 
- One `<region>` per unique `line:X%` value. Formula: X ≥ 80 → bottom (`displayAlign=after`, originY=X−15%); X ≤ 20 → top (`before`); otherwise middle (`before`).
- `enc.Indent` is deliberately **not** used — whitespace inside `<p>` is rendered as content by TTML players, causing off-centre alignment. Indentation is applied manually to structural elements only.
 
## ASS output notes
 
- PlayRes: 1920×1080. `\pos` coordinates scale with this.
- Colours are BGR (`#RRGGBB` → `&H00BBGGRR&`).
- The dominant style of a Dialogue line is the top-level `<v>` voice with the most text, preferring voices whose style isn't bold (bold voices are usually speaker labels like `<v ID>SAM:</v>`); ties go to the first.
- Goal: match how a WebVTT renderer would show the cue. `renderNodesASS` flattens the cue into styled runs (`collectRunsASS`), then emits an override block only where formatting changes between runs (both directions: `\b0`/`\i0`/`\u0`, never `{\r}`); whitespace-only runs never trigger an override, and no trailing close tags are written. Cascade: text outside any `<v>` (e.g. the `- ` dialogue dash) is unstyled default white even on a coloured voice's line; each `<v>` *replaces* colour/bold/italic with its own style (unstyled voice → white); `<c.class>`, `<b>`, `<i>`, `<u>` layer on top, and explicit `<b>`/`<i>` survive into nested voices.
- Regression test: `go test ./...` (`converter_ass_test.go`).
- `line:90%` (default) uses the style's `MarginV=30` with no position override. All other `line:X%` values become `{\an8\pos(960,Y)}`.

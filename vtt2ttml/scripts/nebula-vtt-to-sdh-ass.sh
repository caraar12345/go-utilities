#!/bin/sh
# nebula-sonarr-proxy post-download hook: convert each kept WebVTT subtitle
# to ASS with vtt2ttml and save it next to the original as <name>.sdh.ass,
# e.g. "Show - S01E01 - Title.en.vtt" -> "Show - S01E01 - Title.en.sdh.ass".
#
# nebula-sonarr-proxy calls post_download.scripts as
#   <script> <video> [<subtitle> ...]
# (no shell, from the job directory, before Sonarr imports the files), so the
# .sdh.ass lands in the job folder and Sonarr imports it with the video.
# Requires nebula.save_subtitles: true, otherwise no .vtt is passed in.
#
# The script can also be run by hand on any .vtt files; arguments that aren't
# .vtt (such as the video) are ignored.
#
# vtt2ttml is found via, in order: $VTT2TTML, a vtt2ttml binary next to this
# script, then $PATH.
#
# Exit status: 0 if every .vtt converted (or there were none), 1 otherwise.

set -u

log() { printf 'nebula-vtt-to-sdh-ass: %s\n' "$*" >&2; }

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
if [ -n "${VTT2TTML:-}" ]; then
	tool=$VTT2TTML
elif [ -x "$script_dir/vtt2ttml" ]; then
	tool=$script_dir/vtt2ttml
elif command -v vtt2ttml >/dev/null 2>&1; then
	tool=$(command -v vtt2ttml)
else
	log "vtt2ttml not found: set VTT2TTML, put it next to this script, or add it to PATH"
	exit 1
fi
if [ ! -x "$tool" ]; then
	log "vtt2ttml at $tool is not executable"
	exit 1
fi

status=0
converted=0
for src in "$@"; do
	case $src in
	*.vtt | *.VTT) ;;
	*) continue ;;
	esac
	if [ ! -f "$src" ]; then
		log "skipping $src: not a file"
		status=1
		continue
	fi

	dest=${src%.*}.sdh.ass
	# Write to a temporary file first so a failed run never leaves a
	# truncated .ass for Sonarr to import.
	tmp=$dest.tmp.$$
	if "$tool" -format ass "$src" "$tmp" && mv -f "$tmp" "$dest"; then
		log "wrote $dest"
		converted=$((converted + 1))
	else
		rm -f "$tmp"
		log "failed to convert $src"
		status=1
	fi
done

if [ "$converted" -eq 0 ] && [ "$status" -eq 0 ]; then
	log "no .vtt subtitles given (is nebula.save_subtitles enabled?)"
fi
exit "$status"

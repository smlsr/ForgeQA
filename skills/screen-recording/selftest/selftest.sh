#!/bin/sh
# Checks the tools the recording service needs, then records a virtual display for
# three seconds and verifies the result with ffprobe.
#
#   sh selftest.sh --tools   only check that the tools exist
#   sh selftest.sh           tools plus a three second capture
set -eu

for tool in ffmpeg ffprobe Xvfb; do
  command -v "$tool" >/dev/null 2>&1 || { echo "selftest: $tool is not installed" >&2; exit 1; }
done
ffmpeg -hide_banner -encoders 2>/dev/null | grep -q libvpx || { echo "selftest: ffmpeg has no libvpx" >&2; exit 1; }
ffmpeg -hide_banner -encoders 2>/dev/null | grep -q libopus || { echo "selftest: ffmpeg has no libopus" >&2; exit 1; }
ffmpeg -hide_banner -devices 2>/dev/null | grep -q x11grab || { echo "selftest: ffmpeg has no x11grab" >&2; exit 1; }
echo "selftest: tools ok"
[ "${1:-}" = "--tools" ] && exit 0

dir=$(mktemp -d)
display=:${QA_SELFTEST_DISPLAY:-98}
xvfb=""
cleanup() {
  [ -n "$xvfb" ] && kill "$xvfb" 2>/dev/null || true
  rm -rf "$dir"
}
trap cleanup EXIT

Xvfb "$display" -screen 0 1280x800x24 -nolisten tcp >"$dir/xvfb.log" 2>&1 &
xvfb=$!
sleep 1
ffmpeg -y -hide_banner -v error -f x11grab -video_size 1280x800 -framerate 15 -i "$display" \
  -c:v libvpx -b:v 1M -deadline realtime -cpu-used 8 -pix_fmt yuv420p -t 3 "$dir/run.webm"

streams=$(ffprobe -v error -show_entries stream=codec_type -of csv=p=0 "$dir/run.webm")
[ "$streams" = "video" ] || { echo "selftest: run.webm has streams '$streams', want video" >&2; exit 1; }
duration=$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$dir/run.webm")
awk -v d="$duration" 'BEGIN { exit !(d > 2.5 && d < 3.8) }' || { echo "selftest: duration $duration, want about 3" >&2; exit 1; }
echo "selftest: desktop capture ok ($duration s)"

#!/bin/bash
# Builds the how-to videos from captured stills (see record.md for the screens):
#   build.sh <stills dir> <out dir> [id ...]
# Each still is padded onto a 1920x1080 paper frame, slowly zoomed (as homepage-film/build-film.sh),
# and crossfaded into the next. Writes <out>/<id>.mp4, <id>.jpg (poster: the last, finished-result
# still) and <id>.en.vtt (one cue per still), and copies the captions to captions/ beside this script.
# Captions are only the .vtt track: this ffmpeg has no drawtext, so nothing is burned in.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
S="$(cd "$1" && pwd)"; OUT="$(mkdir -p "$2" && cd "$2" && pwd)"; shift 2
BADGE="$HERE/badge.png"   # "Demo store", on storefront stills
PAPER=0xF7F6F2   # admin paper background, sampled from a still's corner
FADE=0.5
ff() { ffmpeg -loglevel error -y "$@"; }

# id|still|seconds|badge|caption
SHOTS='
logo-and-theme|logo-and-theme-1|9||Go to Branding, Identity. Upload your logo and favicon.
logo-and-theme|logo-and-theme-3|8||Open the Theme tab. Pick light or dark mode.
logo-and-theme|logo-and-theme-4|7||Choose a palette colour and a background.
logo-and-theme|logo-and-theme-5|9|badge|Your shop shows the new logo and colours straight away.
policies|policies-1|9||Go to Branding and open the Policies tab.
policies|policies-2|9||Write your return policy, then select Save changes.
policies|policies-3|8||On the Pages tab, edit your FAQ, shipping, contact and more.
policies|policies-4|8|badge|Shoppers see your return policy on your shop.
shipping|shipping-1|11||Go to Shipping. Add the places you ship from.
shipping|shipping-2|11||Mark8ly shipping is included. You need no API key.
shipping|shipping-3|10||Add your own couriers if you like, then choose how you ship.
share-link|share-link-1|11||Go to Settings, Stores. Your shop address is listed here.
share-link|share-link-2|9||This is your shop address. Send it to your customers.
share-link|share-link-3|12|badge|Anyone with the link can open your shop and buy.
first-order|first-order-1|10||New orders appear in Orders. Open one to start.
first-order|first-order-2|11||Check the items, then select Mark fulfilled once packed.
first-order|first-order-3|11||Add the courier and tracking number, then mark it delivered.
'

ts() { awk -v t="$1" 'BEGIN { ms = int(t * 1000 + 0.5); printf "%02d:%02d:%02d.%03d", ms / 3600000, (ms / 60000) % 60, (ms / 1000) % 60, ms % 1000 }'; }

# segment <still> <seconds> <badge> <out>: padded (strips at most 2x), zoomed to 1.04
segment() {
  local chain="scale=w='min(3600,iw*4)':h=2000:force_original_aspect_ratio=decrease,pad=3840:2160:(ow-iw)/2:(oh-ih)/2:color=$PAPER,zoompan=z='min(zoom+0.0003,1.04)':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=$(( $2 * 30 )):s=1920x1080:fps=30,setsar=1"
  local enc="-c:v libx264 -crf 14 -preset fast -pix_fmt yuv420p -r 30 -an"
  if [ "$3" = badge ]; then ff -loop 1 -i "$S/$1.png" -i "$BADGE" -filter_complex "[0:v]${chain}[v];[v][1:v]overlay=28:28" -t "$2" $enc "$4"
  else ff -loop 1 -i "$S/$1.png" -vf "$chain" -t "$2" $enc "$4"; fi
}

build() {
  local id="$1" tmp; tmp="$(mktemp -d)"
  local inputs=() graph="" prev="0:v" n=0 off=0 start=0 last=0 vtt="WEBVTT"$'\n'
  local count; count=$(grep -c "^$id|" <<<"$SHOTS")
  while IFS='|' read -r _ still secs badge caption; do
    segment "$still" "$secs" "$badge" "$tmp/$n.mp4"
    inputs+=(-i "$tmp/$n.mp4")
    # Cue boundaries sit mid-crossfade; the last cue ends at the end of the video.
    local end; if [ $((n + 1)) -eq "$count" ]; then end=$(awk -v o="$off" -v s="$secs" 'BEGIN{print o+s}')
    else end=$(awk -v o="$off" -v s="$secs" -v f="$FADE" 'BEGIN{print o+s-f/2}'); fi
    vtt+=$'\n'"$(ts "$start") --> $(ts "$end")"$'\n'"$caption"$'\n'
    if [ "$n" -gt 0 ]; then graph+="[$prev][$n:v]xfade=transition=fade:duration=$FADE:offset=$off[x$n];"; prev="x$n"; fi
    off=$(awk -v o="$off" -v s="$secs" -v f="$FADE" 'BEGIN{print o+s-f}'); start="$end"; last="$secs"; n=$((n + 1))
  done < <(grep "^$id|" <<<"$SHOTS")
  [ "$n" -gt 0 ] || { echo "no shots for $id" >&2; exit 1; }
  ff "${inputs[@]}" -filter_complex "${graph%;}" -map "[$prev]" \
    -c:v libx264 -crf "${CRF:-25}" -preset slow -tune stillimage -pix_fmt yuv420p -movflags +faststart -an "$OUT/$id.mp4"
  local total; total=$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$OUT/$id.mp4")
  ff -ss "$(awk -v t="$total" -v l="$last" 'BEGIN{print t-l/2}')" -i "$OUT/$id.mp4" -frames:v 1 -vf scale=1280:-2 -q:v 5 "$OUT/$id.jpg"
  printf '%s' "$vtt" > "$OUT/$id.en.vtt"
  mkdir -p "$HERE/captions"; cp "$OUT/$id.en.vtt" "$HERE/captions/$id.en.vtt"
  echo "$id ${total}s $(( $(wc -c < "$OUT/$id.mp4") / 1024 ))KB poster $(( $(wc -c < "$OUT/$id.jpg") / 1024 ))KB"
  rm -rf "${tmp:?}"
}

ids=("$@"); [ ${#ids[@]} -gt 0 ] || ids=(logo-and-theme policies shipping share-link first-order)
for id in "${ids[@]}"; do build "$id"; done

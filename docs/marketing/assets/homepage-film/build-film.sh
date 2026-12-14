#!/bin/bash
# Builds the 32s homepage film: two Flow clips (flow/, portrait, cropped to 16:9) and five real screens as stills.
set -euo pipefail
FLOW="$(cd "$(dirname "$0")" && pwd)/flow"
S="$1"; C="$2"; APP="$3"; cd "$C"
E="-c:v libx264 -crf 16 -preset fast -pix_fmt yuv420p -r 30 -an"
ff() { ffmpeg -loglevel error -y "$@"; }
# still <image> <seconds> <out> [pre-crop w:h:x:y] [badge]
still() {
  local pre="${4:-}"; local chain=""
  [ -n "$pre" ] && chain="$pre,"
  chain="${chain}scale=3840:2160:force_original_aspect_ratio=increase,crop=3840:2160,zoompan=z='min(zoom+0.0003,1.04)':x='iw/2-(iw/zoom/2)':y='ih/2-(ih/zoom/2)':d=$(( $2 * 30 )):s=1920x1080:fps=30,setsar=1"
  if [ "${5:-}" = badge ]; then ff -loop 1 -i "$1" -i badge.png -filter_complex "[0:v]${chain}[v];[v][1:v]overlay=28:28" -t "$2" $E "$3"
  else ff -loop 1 -i "$1" -vf "$chain" -t "$2" $E "$3"; fi
}
# clip <portrait mp4> <start> <src seconds> <crop y> <out>: 1080x608 band, squeezed into 4s
clip() { ff -ss "$2" -t "$3" -i "$1" -vf "crop=1080:608:0:$4,scale=1920:1080:flags=lanczos,setpts=PTS*4/$3,fps=30,setsar=1" -t 4 $E "$5"; }
clip "$FLOW/1-hook-sorting-order-slips.mp4" 1 4 300 n1.mp4
still "$S/1-signup.png" 4 n2.mp4
still "$S/admin-form.jpg" 6 n3.mp4 crop=1100:619:275:120 badge
still "$S/2-product.png" 4 n4.mp4 "" badge
clip "$FLOW/2-turn-clears-table-picks-phone.mp4" 0 6 420 n5.mp4
still "$S/3-checkout.png" 3 n6a.mp4 "" badge
still "$S/admin-orders-clean.png" 3 n6b.mp4 "" badge
ff -ss 53 -t 4 -i old.mp4 -vf setsar=1 $E n7.mp4
ff -i n1.mp4 -i n2.mp4 -i n3.mp4 -i n4.mp4 -i n5.mp4 -i n6a.mp4 -i n6b.mp4 -i n7.mp4 \
  -filter_complex "[0:v][1:v][2:v][3:v][4:v][5:v][6:v][7:v]concat=n=8:v=1:a=0[v]" -map "[v]" \
  -c:v libx264 -crf "${CRF:-25}" -preset slow -pix_fmt yuv420p -movflags +faststart -an new2.mp4

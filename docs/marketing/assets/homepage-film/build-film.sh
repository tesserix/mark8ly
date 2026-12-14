#!/bin/bash
# Builds the 32s homepage film: three Flow clips (flow/, portrait, cropped to 16:9) and real screens,
# as stills and on the phones in the share and packing clips (phone-screen.sh).
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"; FLOW="$HERE/flow"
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
# Share: the shop's product page on the phone she taps.
bash "$HERE/phone-screen.sh" "$FLOW/3-share-green-screen-phone.mp4" "$HERE/6-phone-product.png" 464 850 176 360 0 c3.mp4
clip c3.mp4 0 6 730 n5.mp4
still "$S/3-checkout.png" 3 n6a.mp4 "" badge
# Order: the admin's order page on the phone beside the parcel. That phone lies notch-down,
# so the clip is turned 180 degrees first to make the screen read upright.
bash "$HERE/phone-screen.sh" "$FLOW/4-order-packing-shirt.mp4" "$HERE/7-phone-order.png" 49 848 160 334 -3.6 c4.mp4 "hflip,vflip,"
ff -ss 1.2 -t 4.5 -i c4.mp4 -vf "crop=1080:608:0:740,scale=1920:1080:flags=lanczos,setpts=PTS*3/4.5,fps=30,setsar=1" -t 3 $E n6b.mp4
ff -ss 53 -t 4 -i old.mp4 -vf setsar=1 $E n7.mp4
ff -i n1.mp4 -i n2.mp4 -i n3.mp4 -i n4.mp4 -i n5.mp4 -i n6a.mp4 -i n6b.mp4 -i n7.mp4 \
  -filter_complex "[0:v][1:v][2:v][3:v][4:v][5:v][6:v][7:v]concat=n=8:v=1:a=0[v]" -map "[v]" \
  -c:v libx264 -crf "${CRF:-25}" -preset slow -pix_fmt yuv420p -movflags +faststart -an new2.mp4

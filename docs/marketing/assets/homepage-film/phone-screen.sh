#!/bin/bash
# comp <clip.mp4> <shot.png> <x> <y> <w> <h> <rotate deg> <out> [filters applied to the clip first, ending in a comma]
# Puts a screen capture behind the green phone screen. The key is "green well above red and blue",
# written out with geq because chromakey also ate the wooden table.
set -euo pipefail
ffmpeg -v error -y -i "$1" -loop 1 -i "$2" -filter_complex "color=c=black:s=1080x1920:r=24[bg];[1:v]scale=${5}:${6}:flags=lanczos,format=rgba,rotate=${7}*PI/180:c=none:ow=rotw(${7}*PI/180):oh=roth(${7}*PI/180)[s];[bg][s]overlay=x=${3}:y=${4}:shortest=0[under];[0:v]${9:-}format=gbrap,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='if(gt(g(X,Y),110),clip(255-(g(X,Y)-1.35*max(r(X,Y),b(X,Y)))*14,0,255),255)',despill=type=green[fg];[under][fg]overlay=shortest=1[v]" -map "[v]" -t 6 -c:v libx264 -crf 14 -preset fast -pix_fmt yuv420p -an "$8"

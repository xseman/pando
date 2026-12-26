#!/usr/bin/env bash
# The plate around a recording (MarginFill): a misty blue gradient with the
# shadow and the hairline of the window vhs lays over it. The shadow has to sit
# where the window does, so a plate is made for one size: Width, Height and
# Margin are those of the tape.
#
#   bg.sh docs/demo/bg.png 1350 890 48
set -euo pipefail

out=${1}
width=${2}
height=${3}
margin=${4}

window_width=$((width - 2 * margin))
window_height=$((height - 2 * margin))
blur=$((margin * 28 / 100))
drop=$((margin * 15 / 100))
ink=0x1e293b

# The distance to the window's rounded edge (BorderRadius 10): the hairline is
# the pixel right outside it.
dx="max(abs(X-(W-1)/2)-${window_width}/2+10,0)"
dy="max(abs(Y-(H-1)/2)-${window_height}/2+10,0)"
hairline="if(between(hypot(${dx},${dy}),10,11),56,0)"

ffmpeg -v error -y \
	-f lavfi -i "gradients=s=${width}x${height}:c0=0xeaf1fb:c1=0xdfe9f7:x0=0:y0=0:x1=${width}:y1=${height}" \
	-f lavfi -i "color=${ink}@0.26:s=${window_width}x${window_height},format=rgba,pad=${width}:${height}:${margin}:$((margin + drop)):${ink}@0,gblur=${blur}" \
	-f lavfi -i "color=${ink}:s=${width}x${height},format=rgba,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='${hairline}'" \
	-filter_complex "[0][1]overlay=format=gbrp[shadow];[shadow][2]overlay=format=gbrp" \
	-frames:v 1 "${out}"

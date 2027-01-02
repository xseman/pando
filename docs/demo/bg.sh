#!/usr/bin/env bash
# The plate around a recording (MarginFill): white, with the shadow and the
# hairline of the window vhs lays over it. The shadow has to sit where the window
# does, so a plate is made for one size: Width, Height and Margin are those of
# the tape, and the window's radius is its BorderRadius.
#
#   bg.sh docs/demo/bg.png 1318 858 32
set -euo pipefail

out=${1}
width=${2}
height=${3}
margin=${4}
radius=${5:-10}

blur=$((margin * 32 / 100))
drop=$((margin * 15 / 100))
ink=0x1e293b

# How far a pixel is from the straight part of the window's edge: up to the
# radius is inside, and the hairline is right outside it.
dx="max(abs(X-(W-1)/2)-W/2+${margin}+${radius},0)"
dy="max(abs(Y-(H-1)/2)-H/2+${margin}+${radius},0)"
window="lte(hypot(${dx},${dy}),${radius})"
hairline="between(hypot(${dx},${dy}),${radius},${radius}+${margin}/32)"

# mask EXPRESSION ALPHA: the ink where the expression holds.
mask() {
	echo "color=${ink}:s=${width}x${height},format=rgba,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='${2}*${1}'"
}

ffmpeg -v error -y \
	-f lavfi -i "color=white:s=${width}x${height},format=gbrp" \
	-f lavfi -i "$(mask "${window}" 107),gblur=${blur}" \
	-f lavfi -i "$(mask "${hairline}" 56)" \
	-filter_complex "[0][1]overlay=y=${drop}:format=gbrp[shadow];[shadow][2]overlay=format=gbrp" \
	-frames:v 1 "${out}"

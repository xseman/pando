#!/usr/bin/env bash
# The README's pictures of the Android app: a phone with the sessions hero.tape
# leaves running. `make demo-hero` runs it after the tape when adb has an
# emulator: a screen of 1080x2400, its image one with root (without the Play
# Store). `make android` builds the app before.
#
#   phone.sh /tmp/pando-rec/hero/pando-state
set -euo pipefail
export PANDO_RUNTIME_DIR=$1/run PANDO_CONFIG_DIR=$1/cfg PANDO_DATA_DIR=$1/data # all three: a daemon started by mistake is the scene's too

if [ "$(adb shell getprop ro.boot.qemu)" != 1 ]; then
	echo "phone.sh: no emulator on adb, the pictures of the phone stay as they are" >&2
	exit
fi

demo=$(dirname "$0")
app=io.github.xseman.pando
shots=$(mktemp -d)
trap 'rm -rf "${shots:?}"; adb shell "umount /system/etc/hosts; am broadcast -a com.android.systemui.demo -e command exit" > /dev/null' EXIT # its own names and clock again

# tap TEXT: what shows TEXT or is described by it, once it is on the screen.
tap() {
	local node left top right bottom
	for _ in $(seq 30); do
		if node=$(adb exec-out uiautomator dump /dev/tty | grep -oE "(text|content-desc)=\"$1\"[^>]*bounds=\"[^\"]*" | head -1); then
			read -r left top right bottom <<< "$(grep -oE '[0-9]+,[0-9]+' <<< "${node##*bounds=}" | tr ',\n' '  ')"
			adb shell input tap $(((left + right) / 2)) $(((top + bottom) / 2))
			return
		fi
	done
	echo "phone.sh: nothing on the phone says $1" >&2
	return 1
}

# back TIMES: closes the keyboard, a menu or a session.
back() {
	for _ in $(seq "$1"); do
		adb shell input keyevent BACK
		sleep 0.5
	done
}

# take NAME: the phone's screen, a window on a white plate as the GIFs are.
take() {
	local corner="hypot(max(abs(X-(W-1)/2)-W/2+60,0),max(abs(Y-(H-1)/2)-H/2+60,0))"
	sleep 2 # until nothing moves
	adb exec-out screencap -p > "$shots/$1.png"
	ffmpeg -v error -y -i "$shots/plate.png" -i "$shots/$1.png" -filter_complex "
		[1]scale=726:-1,crop=726:1612:0:0,format=rgba,geq=r='r(X,Y)':g='g(X,Y)':b='b(X,Y)':a='255*clip(60.5-$corner,0,1)'[window];
		[0][window]overlay=64:64,split[whole][colors];[colors]palettegen[palette];[whole][palette]paletteuse=dither=none
	" -frames:v 1 "$demo/$1.png"
}

"$demo/bg.sh" "$shots/plate.png" 854 1740 64 60

# The phone has the daemon at a port of its own, as the machine "laptop".
adb root > /dev/null
adb wait-for-device
adb reverse tcp:7337 "localfilesystem:$PANDO_RUNTIME_DIR/pando.sock" > /dev/null
adb shell '
	echo "127.0.0.1 localhost laptop" > /data/local/tmp/hosts
	chcon u:object_r:system_file:s0 /data/local/tmp/hosts
	mount --bind /data/local/tmp/hosts /system/etc/hosts
	settings put secure show_ime_with_hard_keyboard 1
	settings put global sysui_demo_allowed 1
	for what in enter "clock -e hhmm 1008" "network -e wifi show -e level 4 -e fully true" "battery -e level 100 -e plugged false" "notifications -e visible false"; do
		am broadcast -a com.android.systemui.demo -e command $what
	done
' > /dev/null
adb install -r "$demo/../../android/build/outputs/apk/release/pando-release.apk" > /dev/null
adb shell "pm clear $app && am start -n $app/pando.MainActivity" > /dev/null
until adb shell dumpsys input_method | grep -q mInputShown=true; do sleep 0.2; done
adb shell input text laptop
tap Connect

# Two work as on hero.png: what the tape gave them may be done by now.
pando session send store_docs 'show Total in the example too' --enter
pando session send coffee_page 'add a footer: open every day from 8 to 18' --enter
pando session wait store_docs --until running > /dev/null
pando session wait coffee_page --until running > /dev/null
take phone-sessions

tap "New session in menu"
take phone-new

# Claude draws images in its fullscreen renderer only, which the GIFs do without.
settings=$PANDO_CONFIG_DIR/claude.json
jq '.tui = "fullscreen" | .env.CLAUDE_CODE_IMAGE_THUMBNAILS = "1"' "$settings" > "$settings.new"
mv "$settings.new" "$settings"
tap default
tap "Fit to this phone"
new=$(pando session ls | jq -r 'max_by(.created).id')
pando session wait "$new" --until idle > /dev/null
pando session send "$new" 'put the prices from menu.png into README.md' --wait --timeout 90000 > /dev/null
take phone-image
back 1

tap count_method
tap "Fit to this phone"
adb shell input tap 540 900 # the session itself, which brings the keyboard up
sleep 1
adb shell input text "'now write a test for it'"
take phone-type
back 2

tap vet_and_run
tap "Fit to this phone"
take phone-answer

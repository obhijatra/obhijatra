#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
#
# Starts an Android emulator that is like a cheap phone (2 GB of memory, 720 x 1600) and waits until it can be
# used. The image is plain Android without any Google service, like the phones the app must also work on.
# Usage: ANDROID_HOME=... android/tools/emulator.sh <system image, such as "system-images;android-29;default;x86_64">
set -euo pipefail

image=$1
sdk="$ANDROID_HOME/cmdline-tools/latest/bin"
name=weak-phone
# Said outright, because avdmanager and the emulator do not agree on where it is when XDG_CONFIG_HOME is set.
export ANDROID_AVD_HOME="${ANDROID_AVD_HOME:-$HOME/.android/avd}"
mkdir -p "$ANDROID_AVD_HOME"

# "yes" ends with an error when sdkmanager stops reading; only sdkmanager's own result counts.
set +o pipefail
yes | "$sdk/sdkmanager" --licenses > /dev/null
set -o pipefail
"$sdk/sdkmanager" --install platform-tools emulator "$image" > /dev/null

echo no | "$sdk/avdmanager" --silent create avd --force --name "$name" --package "$image"
cat >> "$ANDROID_AVD_HOME/$name.avd/config.ini" << 'CONFIG'
hw.ramSize=2048
hw.cpu.ncore=2
hw.lcd.width=720
hw.lcd.height=1600
hw.lcd.density=320
hw.keyboard=yes
hw.camera.back=emulated
hw.camera.front=emulated
hw.gps=yes
disk.dataPartition.size=4G
CONFIG

# Android keeps a picture of every app that leaves the screen. Without these two the emulator cannot give 17 one,
# and Android's own server ends ("Assertion failed: !rcEnc->featureInfo()->hasReadColorBufferDma").
features=()
case "$image" in
  *android-29*) ;;
  *) features=(-feature "GLDirectMem,HasSharedSlotsHostMemoryAllocator") ;;
esac

log="$(cd "$(dirname "$0")/.." && pwd)/build/emulator.log"
mkdir -p "$(dirname "$log")"
nohup "$ANDROID_HOME/emulator/emulator" -avd "$name" -no-window -no-audio -no-boot-anim -no-snapshot \
  -no-metrics -gpu swiftshader_indirect -accel on "${features[@]}" > "$log" 2>&1 &

adb="$ANDROID_HOME/platform-tools/adb"
wait_until_started() {
  if ! timeout 300 "$adb" wait-for-device shell \
    'while [ "$(getprop sys.boot_completed)" != 1 ]; do sleep 1; done'; then
    cat "$log"
    echo "::error::the emulator did not start within five minutes"
    exit 1
  fi
}
wait_until_started

# Android's own programs can be slow on a busy computer. Its message about that ("System UI isn't responding") would
# lie in front of the app until somebody presses it. Without messages Android ends a program that hangs, ours too:
# then its test fails, or first_path.sh finds it gone. Said before Android starts once more, so that it counts then.
"$adb" shell settings put global hide_error_dialogs 1

# be <user number> root|unroot: makes adb's part on the phone run as that user. It ends and starts again for this,
# and just after Android's start it does so by itself too: then the order, or the answer, gets lost.
be() {
  for _ in $(seq 20); do
    if [ "$(timeout 20 "$adb" shell id -u 2> /dev/null)" = "$1" ]; then return; fi
    timeout 20 "$adb" "$2" > /dev/null 2>&1 || true
    sleep 3
  done
  echo "::error::adb on the phone did not change to user $1 within a minute"
  exit 1
}

# What a cheap phone gives one app. The emulator sets this while Android starts, and now and then too late: then
# every app has only 16 MB. So it is said here, and Android's own programs start once more with it.
be 0 root
"$adb" shell 'setprop dalvik.vm.heapgrowthlimit 128m && setprop dalvik.vm.heapsize 256m &&
  setprop sys.boot_completed 0 && stop && start'
wait_until_started
be 2000 unroot
"$adb" shell getprop dalvik.vm.heapgrowthlimit
# Tests wait for what the app does, not for the system's animations.
for scale in window_animation_scale transition_animation_scale animator_duration_scale; do
  "$adb" shell settings put global "$scale" 0
done
"$adb" shell input keyevent 82
"$adb" shell getprop ro.build.fingerprint
# Whether Android can take pictures of the screen; the log says more if it cannot.
if ! "$adb" shell 'screencap -p /data/local/tmp/screen.png && rm /data/local/tmp/screen.png'; then
  echo "This emulator cannot give Android a picture of the screen."
  grep -i 'feature\|graphics\|gpu\|vulkan\|error' "$log" | head -40 || true
fi

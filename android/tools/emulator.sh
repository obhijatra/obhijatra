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
hw.camera.back=virtualscene
hw.gps=yes
disk.dataPartition.size=4G
CONFIG

log="${RUNNER_TEMP:-/tmp}/emulator.log"
nohup "$ANDROID_HOME/emulator/emulator" -avd "$name" -no-window -no-audio -no-boot-anim -no-snapshot \
  -no-metrics -gpu swiftshader_indirect -accel on > "$log" 2>&1 &

adb="$ANDROID_HOME/platform-tools/adb"
if ! timeout 300 "$adb" wait-for-device shell \
  'while [ "$(getprop sys.boot_completed)" != 1 ]; do sleep 1; done'; then
  cat "$log"
  echo "::error::the emulator did not start within five minutes"
  exit 1
fi
# Tests wait for what the app does, not for the system's animations.
for scale in window_animation_scale transition_animation_scale animator_duration_scale; do
  "$adb" shell settings put global "$scale" 0
done
"$adb" shell input keyevent 82
"$adb" shell getprop ro.build.fingerprint

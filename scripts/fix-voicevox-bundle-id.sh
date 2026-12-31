#!/bin/bash
# VOICEVOX ONNX Runtime の配布物は Bundle ID に "_" を含み、Xcode 26 の検証で弾かれる。
# ios/Voicevox に配置した後に実行し、"-" に直す。make setup-voicevox と CI の両方から呼ぶ。
set -euo pipefail

cd "$(dirname "$0")/.."

for plist in ios/Voicevox/voicevox_onnxruntime.xcframework/*/voicevox_onnxruntime.framework/Info.plist; do
  /usr/libexec/PlistBuddy -c "Set :CFBundleIdentifier jp.hiroshiba.voicevox.voicevox-onnxruntime" "$plist"
done

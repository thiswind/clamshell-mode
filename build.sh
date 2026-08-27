#!/bin/bash
# ClamshellMode 打包脚本：编译 + 组装 .app bundle（含图标）
set -e

APP_NAME="ClamshellMode"
BUNDLE="${APP_NAME}.app"

echo "==> 编译"
go build -o "${APP_NAME}" .

echo "==> 组装 .app"
rm -rf "${BUNDLE}"
mkdir -p "${BUNDLE}/Contents/MacOS" "${BUNDLE}/Contents/Resources"
mv "${APP_NAME}" "${BUNDLE}/Contents/MacOS/"
cp assets/icon_1024.png "${BUNDLE}/Contents/Resources/icon.png"
cp Info.plist "${BUNDLE}/Contents/Info.plist"

echo "==> 完成：${BUNDLE}"
echo "    拖入 /Applications 即可使用（首次右键打开）"

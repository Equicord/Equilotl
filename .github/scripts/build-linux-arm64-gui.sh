#!/usr/bin/env bash
set -euo pipefail

cimgui="$(go mod download -json github.com/AllenDang/cimgui-go | python -c 'import json,sys; print(json.load(sys.stdin)["Dir"])')"
if [[ ! -d "$cimgui/thirdparty/glfw" ]]; then
  echo "cimgui-go source directory not found: $cimgui" >&2
  exit 1
fi
glfw_build="$RUNNER_TEMP/glfw-arm64"
cimgui_build="$RUNNER_TEMP/cimgui-arm64"
arm64_lib="$GITHUB_WORKSPACE/vendor/github.com/AllenDang/cimgui-go/lib/linux/arm64"
export PKG_CONFIG_LIBDIR=/usr/lib/aarch64-linux-gnu/pkgconfig:/usr/share/pkgconfig

cmake -S "$cimgui/thirdparty/glfw" -B "$glfw_build" \
  -DCMAKE_SYSTEM_NAME=Linux \
  -DCMAKE_SYSTEM_PROCESSOR=aarch64 \
  -DCMAKE_C_COMPILER=aarch64-linux-gnu-gcc \
  -DCMAKE_CXX_COMPILER=aarch64-linux-gnu-g++ \
  -DGLFW_BUILD_EXAMPLES=OFF \
  -DGLFW_BUILD_TESTS=OFF \
  -DGLFW_BUILD_DOCS=OFF \
  -DGLFW_BUILD_X11=ON \
  -DGLFW_BUILD_WAYLAND=ON
cmake --build "$glfw_build" --parallel 4

cmake -S "$cimgui/lib" -B "$cimgui_build" \
  -DCMAKE_SYSTEM_NAME=Linux \
  -DCMAKE_SYSTEM_PROCESSOR=aarch64 \
  -DCMAKE_C_COMPILER=aarch64-linux-gnu-gcc \
  -DCMAKE_CXX_COMPILER=aarch64-linux-gnu-g++
cmake --build "$cimgui_build" --parallel 4

mkdir -p "$arm64_lib"
cp "$glfw_build/src/libglfw3.a" "$arm64_lib/"
cp "$cimgui_build/cimgui.a" "$arm64_lib/"

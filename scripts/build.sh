#!/usr/bin/env bash
# 一命令构建分发产物：nuxt generate -> 拷贝进 server/webdist/public -> 跨平台 go build。
# 构建机需 bash（Linux/macOS/WSL/Git Bash）；目标平台由下方矩阵决定，与构建机无关。
set -euo pipefail
cd "$(dirname "$0")/.."

# [1] 前端静态产物
pnpm --filter web generate

# [2] 拷进 server 目录树（go:embed 不能跨 ../ 引用）；先清空避免残留过期产物
rm -rf server/webdist/public
mkdir -p server/webdist/public
cp -r web/.output/public/. server/webdist/public/
# 保留占位文件，保证构建后裸编译仍可成功
touch server/webdist/public/.gitkeep

# [3] 交叉编译矩阵（依赖均为纯 Go，CGO_ENABLED=0 即可交叉编译）
# 新增平台：往列表添一项即可
mkdir -p dist
for target in linux/amd64 windows/amd64; do
  os="${target%/*}"
  arch="${target#*/}"
  ext=""
  if [ "$os" = "windows" ]; then ext=".exe"; fi
  echo "==> building dist/agent-web-$os-$arch$ext"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w" \
    -o "dist/agent-web-$os-$arch$ext" ./server
done

# [4] 配置文件随产物分发：dist/ 即为可直接启动的分发目录
cp config.yaml dist/

echo "==> done: dist/"
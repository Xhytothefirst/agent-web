#!/usr/bin/env bash
# 一命令构建分发产物：agent 编译并链接全局 -> nuxt generate -> 拷贝进 server/webdist/public -> 跨平台 go build。
# 构建机需 bash（Linux/macOS/WSL/Git Bash）；目标平台由下方矩阵决定，与构建机无关。
# 开关（环境变量）：SKIP_AGENT=1 跳过 agent 编译与链接；SKIP_LINK=1 只跳过全局链接；FORCE_LINK=1 强制重链。
set -euo pipefail
cd "$(dirname "$0")/.."

SKIP_AGENT="${SKIP_AGENT:-0}"
SKIP_LINK="${SKIP_LINK:-0}"
FORCE_LINK="${FORCE_LINK:-0}"

# 输出 pnpm 全局已链接的 agent 包目录（校验 dist/index.js 仍存在）；未链接输出空。
# 解析用 node（运行 agent 本身即需要 node）；无 node 时视为未链接，只是会重复链接。
linked_agent_dir() {
  pnpm list --global --depth 0 --json 2>/dev/null | node -e '
let s = "";
process.stdin.on("data", (d) => (s += d)).on("end", () => {
  try {
    const fs = require("fs"), path = require("path");
    for (const p of [].concat(JSON.parse(s))) {
      const dep = p.dependencies && p.dependencies.agent;
      if (dep && dep.path && fs.existsSync(path.join(dep.path, "dist", "index.js"))) {
        process.stdout.write(dep.path);
        return;
      }
    }
  } catch (e) {
    // 解析失败即视为未链接
  }
});
' || true
}

# [1] agent 子项目编译（tsc -> dist/，并把 model_schema.json 一并带过去）
if [ "$SKIP_AGENT" != "1" ]; then
  echo "==> [1/6] pnpm --filter agent build"
  pnpm --filter agent build
  [ -f agent/dist/index.js ] || { echo "agent 编译产物不存在：agent/dist/index.js" >&2; exit 1; }

  # [2] 链接到 pnpm 全局依赖，暴露 agent-rpc 命令
  if [ "$SKIP_LINK" != "1" ]; then
    echo "==> [2/6] pnpm link agent -> 全局依赖 (agent-rpc)"
    agent_abs="$PWD/agent"
    agent_spec="$agent_abs"
    if command -v cygpath >/dev/null 2>&1; then
      # Git Bash / Cygwin 下 pnpm 是原生程序，link: 里的路径不会被自动转换，需转成 Windows 绝对路径
      agent_spec="$(cygpath -w "$agent_abs")"
    fi

    link_help="$(pnpm link --help 2>/dev/null || true)"
    if [ "$FORCE_LINK" != "1" ] && [ -n "$(linked_agent_dir)" ]; then
      # 全局链接是符号链接，重新编译即时生效，无需每次重链
      # （pnpm 12 每次 add -g link: 会在全局落一份新的隔离目录）
      echo "      已存在全局链接，跳过（FORCE_LINK=1 可强制重链）"
    elif [ -n "$link_help" ] && printf '%s' "$link_help" | grep -q -- '--global'; then
      # pnpm < 11：经典写法
      (cd agent && pnpm link --global)
    else
      # pnpm >= 11 移除了 link --global，改用 link: 协议保留符号链接语义
      pnpm add --global "link:$agent_spec"
    fi

    # 校验 shim 生成情况，顺带提示 PATH 配置
    global_bin="$(pnpm bin --global 2>/dev/null | tail -1)"
    if [ -n "$global_bin" ] && { [ -e "$global_bin/agent-rpc" ] || [ -e "$global_bin/agent-rpc.cmd" ]; }; then
      echo "      agent-rpc -> $global_bin"
      # Git Bash 下 PATH 是 POSIX 形式，比较前先转换
      global_bin_path="$global_bin"
      if command -v cygpath >/dev/null 2>&1; then
        global_bin_path="$(cygpath -u "$global_bin")"
      fi
      case ":$PATH:" in
        *":$global_bin_path:"*) ;;
        *) echo "警告：pnpm 全局 bin 目录不在 PATH 中，agent-rpc 无法直接调用；请执行 pnpm setup 后重开终端" >&2 ;;
      esac
    else
      echo "警告：未在全局 bin 目录（$global_bin）找到 agent-rpc，请检查 pnpm 全局配置" >&2
    fi
  else
    echo "==> [2/6] 已跳过 agent 全局链接 (SKIP_LINK=1)"
  fi
else
  echo "==> [1/6][2/6] 已跳过 agent 编译与链接 (SKIP_AGENT=1)"
fi

# [3] 前端静态产物
echo "==> [3/6] pnpm --filter web generate"
pnpm --filter web generate

# [4] 拷进 server 目录树（go:embed 不能跨 ../ 引用）；先清空避免残留过期产物
echo "==> [4/6] 同步静态产物到 server/webdist/public"
rm -rf server/webdist/public
mkdir -p server/webdist/public
cp -r web/.output/public/. server/webdist/public/
# 保留占位文件，保证构建后裸编译仍可成功
touch server/webdist/public/.gitkeep

# [5] 交叉编译矩阵（依赖均为纯 Go，CGO_ENABLED=0 即可交叉编译）
# 新增平台：往列表添一项即可
mkdir -p dist
for target in linux/amd64 windows/amd64; do
  os="${target%/*}"
  arch="${target#*/}"
  ext=""
  if [ "$os" = "windows" ]; then ext=".exe"; fi
  echo "==> [5/6] building dist/agent-web-$os-$arch$ext"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w" \
    -o "dist/agent-web-$os-$arch$ext" ./server
done

# [6] 配置文件随产物分发：dist/ 即为可直接启动的分发目录
echo "==> [6/6] 复制 config.yaml 到 dist/"
cp config.yaml dist/

echo "==> done: dist/"

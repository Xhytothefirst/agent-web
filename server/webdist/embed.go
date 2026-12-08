// Package webdist 内嵌构建时拷贝进来的 web 静态产物。
// public/ 由 scripts/build.sh 填充（nuxt generate 产物），仓库中仅提交 .gitkeep
// 占位，保证未构建前端时 go build 仍可成功。
package webdist

import "embed"

//go:embed all:public
var FS embed.FS

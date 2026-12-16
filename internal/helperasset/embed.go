// Package helperasset 内嵌 OpenWithHelper.app，使 openwith 成为单文件分发。
//
// 构建时（make helper / make build）会把 Swift 编译产物放进 OpenWithHelper.app/，
// go:embed 把它打进主二进制；运行时释放到缓存目录后由 platform 层使用。
// 没有构建 helper 时目录里只有 Contents/Resources/PLACEHOLDER 占位文件，Available() 返回 false。
package helperasset

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io"
	"io/fs"
	"sort"
)

//go:embed all:OpenWithHelper.app
var embedded embed.FS

const (
	// Root 是内嵌目录名。
	Root = "OpenWithHelper.app"
	// ExecRel 是可执行文件在 .app 内的相对路径。
	ExecRel = "Contents/MacOS/OpenWithHelper"
)

// FS 返回内嵌文件系统（根为 OpenWithHelper.app）。
// 注意必须用 all: 前缀：否则 go:embed 会跳过以 _ 或 . 开头的文件，
// 丢掉 Contents/_CodeSignature/CodeResources，释放出的 .app 签名校验会失败。
func FS() fs.FS { return embedded }

// Available 报告构建时是否真的把 helper 嵌入了（只有 PLACEHOLDER 占位时为 false）。
func Available() bool {
	_, err := fs.Stat(embedded, Root+"/"+ExecRel)
	return err == nil
}

// Hash 返回内嵌 helper 目录内容的稳定 sha256（用于判断缓存是否过期）。
func Hash() string {
	h := sha256.New()
	var names []string
	_ = fs.WalkDir(embedded, Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		names = append(names, p)
		return nil
	})
	sort.Strings(names)
	for _, n := range names {
		_, _ = io.WriteString(h, n)
		f, err := embedded.Open(n)
		if err != nil {
			continue
		}
		_, _ = io.Copy(h, f)
		_ = f.Close()
	}
	return hex.EncodeToString(h.Sum(nil))
}

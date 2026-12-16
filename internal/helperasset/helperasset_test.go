package helperasset

import "testing"

func TestEmbedFSHasPlaceholder(t *testing.T) {
	// 至少能列出根目录（未构建 helper 时里面只有 PLACEHOLDER）
	entries, err := FS().Open(Root)
	if err != nil {
		t.Fatalf("embed 缺失 %s: %v（PLACEHOLDER 占位文件应存在）", Root, err)
	}
	defer entries.Close()
}

func TestAvailableAndHash(t *testing.T) {
	if !Available() {
		t.Skip("未构建 helper（make helper 后才有内嵌产物）")
	}
	h1, h2 := Hash(), Hash()
	if h1 == "" || h1 != h2 {
		t.Fatalf("Hash 不稳定: %q vs %q", h1, h2)
	}
	if len(h1) != 64 {
		t.Errorf("sha256 长度 = %d, want 64", len(h1))
	}
}

//go:build !unix

package platform

import (
	"os"
	"time"
)

// 非 unix 平台（本项目只支持 macOS）：退化为不加锁，仅保证能编译。
func acquireFileLock(path string, timeout time.Duration) (*helperLock, bool, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	return &helperLock{f: f}, true, nil
}

func unlockFile(f *os.File) {}

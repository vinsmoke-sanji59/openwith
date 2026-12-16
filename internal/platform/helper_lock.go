package platform

import "os"

// helperLock 是释放内嵌 helper 用的跨进程互斥锁。
// 具体实现在 helper_lock_unix.go（flock）与 helper_lock_other.go（退化）。
type helperLock struct {
	f *os.File
}

// Release 释放锁并关闭文件。
func (l *helperLock) Release() {
	if l == nil || l.f == nil {
		return
	}
	unlockFile(l.f)
	_ = l.f.Close()
	l.f = nil
}

//go:build darwin && cgo

package platform

/*
#cgo CFLAGS: -Wno-deprecated-declarations
#cgo LDFLAGS: -framework CoreServices -framework CoreFoundation -ldl
#include <stdlib.h>
#include <string.h>
#include <dlfcn.h>
#include <stdio.h>
#include <CoreServices/CoreServices.h>
#include <CoreFoundation/CoreFoundation.h>

static CFStringRef ow_mkstr(const char *s) {
    if (!s) return NULL;
    return CFStringCreateWithCString(kCFAllocatorDefault, s, kCFStringEncodingUTF8);
}

static char *ow_dup_cfstr(CFStringRef s) {
    if (!s) return NULL;
    CFIndex max = CFStringGetMaximumSizeForEncoding(CFStringGetLength(s), kCFStringEncodingUTF8) + 1;
    if (max <= 1) return NULL;
    char *buf = (char *)malloc((size_t)max);
    if (!buf) return NULL;
    if (!CFStringGetCString(s, buf, max, kCFStringEncodingUTF8)) { free(buf); return NULL; }
    return buf;
}

typedef struct { char *buf; size_t len, cap; int oom; } ow_sb;

static void ow_sb_init(ow_sb *b) {
    b->cap = 512; b->len = 0; b->oom = 0;
    b->buf = (char *)malloc(b->cap);
    if (!b->buf) { b->oom = 1; return; }
    b->buf[0] = 0;
}

static void ow_sb_put(ow_sb *b, const char *s, size_t n) {
    if (b->oom) return;
    if (b->len + n + 1 > b->cap) {
        size_t c = b->cap;
        while (c < b->len + n + 1) c *= 2;
        char *nb = (char *)realloc(b->buf, c);
        if (!nb) { b->oom = 1; return; }
        b->buf = nb; b->cap = c;
    }
    memcpy(b->buf + b->len, s, n);
    b->len += n;
    b->buf[b->len] = 0;
}

static void ow_sb_json_str(ow_sb *b, CFStringRef s) {
    char *c = ow_dup_cfstr(s);
    ow_sb_put(b, "\"", 1);
    if (c) {
        for (unsigned char *p = (unsigned char *)c; *p; p++) {
            unsigned char ch = *p;
            if (ch == '"' || ch == '\\') {
                char esc[2]; esc[0] = '\\'; esc[1] = (char)ch; ow_sb_put(b, esc, 2);
            } else if (ch < 0x20) {
                char esc[6];
                snprintf(esc, sizeof(esc), "\\u%04x", ch);
                ow_sb_put(b, esc, 6);
            } else {
                ow_sb_put(b, (const char *)p, 1);
            }
        }
        free(c);
    }
    ow_sb_put(b, "\"", 1);
}

static char *ow_sb_finish(ow_sb *b) {
    if (b->oom) { free(b->buf); return NULL; }
    return b->buf;
}

static char *ow_uti_for_extension(const char *ext) {
    CFStringRef e = ow_mkstr(ext);
    if (!e) return NULL;
    CFStringRef u = UTTypeCreatePreferredIdentifierForTag(kUTTagClassFilenameExtension, e, NULL);
    CFRelease(e);
    if (!u) return NULL;
    char *out = ow_dup_cfstr(u);
    CFRelease(u);
    return out;
}

static char *ow_default_handler(const char *uti, int *status) {
    *status = -1;
    CFStringRef u = ow_mkstr(uti);
    if (!u) return NULL;
    CFStringRef h = LSCopyDefaultRoleHandlerForContentType(u, kLSRolesAll);
    CFRelease(u);
    if (!h) { *status = 1; return NULL; }
    char *out = ow_dup_cfstr(h);
    CFRelease(h);
    if (out) *status = 0;
    return out;
}

static char *ow_scheme_handler(const char *scheme, int *status) {
    *status = -1;
    CFStringRef s = ow_mkstr(scheme);
    if (!s) return NULL;
    CFStringRef h = LSCopyDefaultHandlerForURLScheme(s);
    CFRelease(s);
    if (!h) { *status = 1; return NULL; }
    char *out = ow_dup_cfstr(h);
    CFRelease(h);
    if (out) *status = 0;
    return out;
}

static char *ow_all_handlers_json(const char *uti) {
    CFStringRef u = ow_mkstr(uti);
    if (!u) return NULL;
    CFArrayRef arr = LSCopyAllRoleHandlersForContentType(u, kLSRolesAll);
    CFRelease(u);
    ow_sb b; ow_sb_init(&b);
    ow_sb_put(&b, "[", 1);
    if (arr) {
        CFIndex n = CFArrayGetCount(arr);
        for (CFIndex i = 0; i < n; i++) {
            CFStringRef s = (CFStringRef)CFArrayGetValueAtIndex(arr, i);
            if (i) ow_sb_put(&b, ",", 1);
            ow_sb_json_str(&b, s);
        }
        CFRelease(arr);
    }
    ow_sb_put(&b, "]", 1);
    return ow_sb_finish(&b);
}

static char *ow_uti_extensions_json(const char *uti) {
    CFStringRef u = ow_mkstr(uti);
    if (!u) return NULL;
    CFArrayRef arr = UTTypeCopyAllTagsWithClass(u, kUTTagClassFilenameExtension);
    CFRelease(u);
    ow_sb b; ow_sb_init(&b);
    ow_sb_put(&b, "[", 1);
    if (arr) {
        CFIndex n = CFArrayGetCount(arr);
        for (CFIndex i = 0; i < n; i++) {
            CFStringRef s = (CFStringRef)CFArrayGetValueAtIndex(arr, i);
            if (i) ow_sb_put(&b, ",", 1);
            ow_sb_json_str(&b, s);
        }
        CFRelease(arr);
    }
    ow_sb_put(&b, "]", 1);
    return ow_sb_finish(&b);
}

// ow_declared_utis_json 依赖私有符号 _UTCopyDeclaredTypeIdentifiers；不可用时返回 NULL。
static char *ow_declared_utis_json(void) {
    void *h = dlopen("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/LaunchServices", RTLD_LAZY);
    if (!h) return NULL;
    CFArrayRef (*fn)(void) = (CFArrayRef (*)(void))dlsym(h, "_UTCopyDeclaredTypeIdentifiers");
    if (!fn) { dlclose(h); return NULL; }
    CFArrayRef arr = fn();
    if (!arr) { dlclose(h); return NULL; }
    ow_sb b; ow_sb_init(&b);
    ow_sb_put(&b, "[", 1);
    CFIndex n = CFArrayGetCount(arr);
    for (CFIndex i = 0; i < n; i++) {
        CFStringRef s = (CFStringRef)CFArrayGetValueAtIndex(arr, i);
        if (i) ow_sb_put(&b, ",", 1);
        ow_sb_json_str(&b, s);
    }
    ow_sb_put(&b, "]", 1);
    CFRelease(arr);
    dlclose(h);
    return ow_sb_finish(&b);
}

static char *ow_app_info_json(const char *bundle_id) {
    CFStringRef bid = ow_mkstr(bundle_id);
    if (!bid) return NULL;
    CFArrayRef urls = LSCopyApplicationURLsForBundleIdentifier(bid, NULL);
    CFRelease(bid);
    if (!urls || CFArrayGetCount(urls) == 0) { if (urls) CFRelease(urls); return NULL; }
    CFURLRef url = (CFURLRef)CFArrayGetValueAtIndex(urls, 0);
    CFRetain(url);
    CFStringRef path = CFURLCopyFileSystemPath(url, kCFURLPOSIXPathStyle);
    CFStringRef name = NULL;
    CFDictionaryRef info = CFBundleCopyInfoDictionaryForURL(url);
    if (info) {
        name = (CFStringRef)CFDictionaryGetValue(info, CFSTR("CFBundleDisplayName"));
        if (!name) name = (CFStringRef)CFDictionaryGetValue(info, CFSTR("CFBundleName"));
        if (name) CFRetain(name);
        CFRelease(info);
    }
    ow_sb b; ow_sb_init(&b);
    ow_sb_put(&b, "{\"path\":", 8);
    ow_sb_json_str(&b, path);
    ow_sb_put(&b, ",\"name\":", 8);
    if (name) ow_sb_json_str(&b, name); else ow_sb_put(&b, "\"\"", 2);
    ow_sb_put(&b, "}", 1);
    if (name) CFRelease(name);
    if (path) CFRelease(path);
    CFRelease(url);
    CFRelease(urls);
    return ow_sb_finish(&b);
}
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"unsafe"

	"github.com/vinsmoke-sanji59/openwith/internal/domain"
)

type darwinManager struct {
	helper   *helperClient
	capsOnce sync.Once
	caps     Capabilities
	appMu    sync.Mutex
	appCache map[string]domain.App
	enumOnce sync.Once
	enumUTIs []string
	enumErr  error
	enumMode EnumerateMode
}

func NewManager(opts Options) HandlerManager {
	m := &darwinManager{appCache: map[string]domain.App{}}
	if !opts.DisableWrite {
		hc, err := newHelperClient(opts.HelperPath)
		if err == nil {
			m.helper = hc
		}
	}
	return m
}

func takeString(p *C.char) (string, bool) {
	if p == nil {
		return "", false
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), true
}

func decodeStringArray(p *C.char) ([]string, error) {
	s, ok := takeString(p)
	if !ok {
		return nil, errors.New("empty result")
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (m *darwinManager) Capabilities(ctx context.Context) (Capabilities, error) {
	m.capsOnce.Do(func() {
		m.caps = Capabilities{
			OSVersion:     macosVersion(),
			EnumerateMode: m.enumerateMode(),
			RoleWritable:  false,
		}
		if m.helper != nil {
			m.caps.WriteSupported = true
			m.caps.HelperPath = m.helper.displayPath()
		} else {
			m.caps.HelperErr = helperHint()
		}
	})
	return m.caps, nil
}

func (m *darwinManager) enumerateMode() EnumerateMode {
	m.enumOnce.Do(func() {
		utis, err := declaredUTIs()
		if err == nil && len(utis) > 0 {
			m.enumUTIs = utis
			m.enumMode = ModePrivateUTI
			return
		}
		m.enumErr = err
		m.enumMode = ModeConfigOnly
	})
	return m.enumMode
}

func declaredUTIs() ([]string, error) {
	return decodeStringArray(C.ow_declared_utis_json())
}

func (m *darwinManager) ListBindings(ctx context.Context) ([]domain.Binding, error) {
	if mode := m.enumerateMode(); mode != ModePrivateUTI {
		return nil, ErrUnsupported
	}
	out := make([]domain.Binding, 0, len(m.enumUTIs))
	for _, uti := range m.enumUTIs {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		h, err := m.getUTI(uti)
		if err != nil {
			return out, err
		}
		if h.IsNone() {
			continue
		}
		b := domain.Binding{
			Target:     domain.Target{Kind: domain.KindUTI, Value: uti},
			Kind:       string(domain.KindUTI),
			Value:      uti,
			UTI:        uti,
			BundleID:   h.BundleID,
			AppName:    h.AppName,
			AppPath:    h.AppPath,
			Source:     string(h.Source),
			Candidates: -1,
			Stale:      h.AppPath == "" || !appExists(h.AppPath),
			Extensions: m.extensionsOf(uti),
		}
		out = append(out, b)
	}
	return out, nil
}

func (m *darwinManager) getUTI(uti string) (domain.Handler, error) {
	cs := C.CString(uti)
	defer C.free(unsafe.Pointer(cs))
	var status C.int
	bid, ok := takeString(C.ow_default_handler(cs, &status))
	if !ok {
		switch status {
		case 1:
			return domain.Handler{Target: domain.Target{Kind: domain.KindUTI, Value: uti}, Source: domain.SourceNone}, nil
		default:
			return domain.Handler{}, fmt.Errorf("query default handler for %s failed", uti)
		}
	}
	app := m.appInfo(bid)
	return domain.Handler{
		Target:   domain.Target{Kind: domain.KindUTI, Value: uti},
		BundleID: bid,
		AppName:  app.Name,
		AppPath:  app.Path,
		Source:   domain.SourceUser,
	}, nil
}

func (m *darwinManager) getScheme(scheme string) (domain.Handler, error) {
	cs := C.CString(scheme)
	defer C.free(unsafe.Pointer(cs))
	var status C.int
	bid, ok := takeString(C.ow_scheme_handler(cs, &status))
	if !ok {
		if status == 1 {
			return domain.Handler{Target: domain.Target{Kind: domain.KindURLScheme, Value: scheme}, Source: domain.SourceNone}, nil
		}
		return domain.Handler{}, fmt.Errorf("query default handler for scheme %s failed", scheme)
	}
	app := m.appInfo(bid)
	return domain.Handler{
		Target:   domain.Target{Kind: domain.KindURLScheme, Value: scheme},
		BundleID: bid,
		AppName:  app.Name,
		AppPath:  app.Path,
		Source:   domain.SourceUser,
	}, nil
}

// UTIForExtension 把扩展名解析为 UTI（可能返回动态 UTI，形如 dyn.xxx）。
func UTIForExtension(ext string) (string, error) {
	cs := C.CString(ext)
	defer C.free(unsafe.Pointer(cs))
	uti, ok := takeString(C.ow_uti_for_extension(cs))
	if !ok {
		return "", fmt.Errorf("resolve UTI for extension %q failed", ext)
	}
	return uti, nil
}

func (m *darwinManager) Get(ctx context.Context, t domain.Target) (domain.Handler, error) {
	switch t.Kind {
	case domain.KindUTI:
		return m.getUTI(t.Value)
	case domain.KindExtension:
		uti, err := UTIForExtension(t.Value)
		if err != nil {
			return domain.Handler{}, err
		}
		h, err := m.getUTI(uti)
		h.Target = t
		return h, err
	case domain.KindURLScheme:
		return m.getScheme(t.Value)
	default:
		return domain.Handler{}, ErrUnsupported
	}
}

func (m *darwinManager) appInfo(bundleID string) domain.App {
	m.appMu.Lock()
	if a, ok := m.appCache[bundleID]; ok {
		m.appMu.Unlock()
		return a
	}
	m.appMu.Unlock()

	app := domain.App{BundleID: bundleID}
	cs := C.CString(bundleID)
	defer C.free(unsafe.Pointer(cs))
	if raw, ok := takeString(C.ow_app_info_json(cs)); ok {
		var info struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}
		if json.Unmarshal([]byte(raw), &info) == nil {
			app.Name = info.Name
			app.Path = info.Path
		}
	}
	m.appMu.Lock()
	m.appCache[bundleID] = app
	m.appMu.Unlock()
	return app
}

func (m *darwinManager) extensionsOf(uti string) []string {
	cs := C.CString(uti)
	defer C.free(unsafe.Pointer(cs))
	exts, err := decodeStringArray(C.ow_uti_extensions_json(cs))
	if err != nil {
		return nil
	}
	return exts
}

func (m *darwinManager) Candidates(ctx context.Context, t domain.Target) ([]domain.App, error) {
	uti, err := utiOf(t)
	if err != nil {
		return nil, err
	}
	cs := C.CString(uti)
	defer C.free(unsafe.Pointer(cs))
	bids, err := decodeStringArray(C.ow_all_handlers_json(cs))
	if err != nil {
		return nil, err
	}
	apps := make([]domain.App, 0, len(bids))
	for _, bid := range bids {
		a := m.appInfo(bid)
		if a.Path == "" {
			a.Path = ""
		}
		apps = append(apps, a)
	}
	return apps, nil
}

func utiOf(t domain.Target) (string, error) {
	switch t.Kind {
	case domain.KindUTI:
		return t.Value, nil
	case domain.KindExtension:
		return UTIForExtension(t.Value)
	case domain.KindURLScheme:
		return "", ErrUnsupported
	default:
		return "", ErrUnsupported
	}
}

func (m *darwinManager) Set(ctx context.Context, t domain.Target, app domain.App) error {
	if m.helper == nil {
		return fmt.Errorf("%w: helper unavailable (%s)", ErrUnsupported, helperHint())
	}
	target := t.Value
	kind := string(t.Kind)
	if t.Kind == domain.KindExtension {
		uti, err := UTIForExtension(t.Value)
		if err != nil {
			return err
		}
		target, kind = uti, string(domain.KindUTI)
	}
	return m.helper.Set(ctx, kind, target, app.BundleID)
}

func helperHint() string {
	if p := os.Getenv("OPENWITH_HELPER"); p != "" {
		return "OPENWITH_HELPER=" + p + " not usable"
	}
	return "helper not found（run make build 以嵌入 helper，或设置 OPENWITH_HELPER）"
}

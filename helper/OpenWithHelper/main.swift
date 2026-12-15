import AppKit
import Foundation
import UniformTypeIdentifiers

// OpenWithHelper：唯一的写入通道。
// 协议：stdin 每行一个 JSON 请求，stdout 每行一个 JSON 响应。
//   {"id":1,"op":"set","kind":"uti|extension|url_scheme","value":"public.json","app":"com.apple.dt.Xcode"}
//   → {"id":1,"ok":true}
//   → {"id":1,"ok":false,"code":-128,"reason":"userCanceled","error":"..."}
//
// 生命周期：stdin 关闭后不再接受新请求，但会等待进行中的请求完成再退出
// （调用方先关 stdin、宽限后才强制结束，避免把「已提交给系统」的写入截断）。

struct Request: Decodable {
    let id: Int
    let op: String
    let kind: String?
    let value: String?
    let app: String?
}

var pending = 0
var inputClosed = false

func writeLine(_ s: String) {
    if let data = (s + "\n").data(using: .utf8) {
        FileHandle.standardOutput.write(data)
    }
}

func jsonEscape(_ s: String) -> String {
    var out = "\""
    for c in s.unicodeScalars {
        switch c {
        case "\"": out += "\\\""
        case "\\": out += "\\\\"
        case "\n": out += "\\n"
        case "\r": out += "\\r"
        case "\t": out += "\\t"
        default:
            if c.value < 0x20 {
                out += String(format: "\\u%04x", c.value)
            } else {
                out.unicodeScalars.append(c)
            }
        }
    }
    return out + "\""
}

// onMain 保证 stdout 写入与 pending/inputClosed 的读写都在主队列上，
// 因为 AppKit 的 completion handler 不保证在主线程回调。
func onMain(_ block: @escaping () -> Void) {
    if Thread.isMainThread {
        block()
    } else {
        DispatchQueue.main.async(execute: block)
    }
}

func respond(_ id: Int, code: Int, reason: String?, error: String? = nil) {
    var line = "{\"id\":\(id),\"ok\":true}"
    if code != 0 || reason != nil || error != nil {
        var parts = ["\"id\":\(id)", "\"ok\":false", "\"code\":\(code)"]
        if let r = reason { parts.append("\"reason\":" + jsonEscape(r)) }
        if let e = error { parts.append("\"error\":" + jsonEscape(e)) }
        line = "{" + parts.joined(separator: ",") + "}"
    }
    onMain { writeLine(line) }
}

// 取消码可能出现在顶层，也可能出现在 NSUnderlyingError 里。
func respondCancelOrFail(_ id: Int, _ err: NSError) {
    let underlying = (err.userInfo["NSUnderlyingError"] as? NSError)?.code
    let isCancel = err.code == -128 || underlying == -128
    respond(id,
            code: isCancel ? -128 : err.code,
            reason: isCancel ? "userCanceled" : "failed",
            error: err.localizedDescription)
}

func finish() {
    onMain {
        pending -= 1
        if pending <= 0 && inputClosed {
            exit(0)
        }
    }
}

func resolveContentType(kind: String, value: String) -> UTType? {
    switch kind {
    case "uti": return UTType(value)
    case "extension": return UTType(filenameExtension: value)
    default: return nil
    }
}

func handle(_ req: Request, done: @escaping () -> Void) {
    guard req.op == "set" else {
        respond(req.id, code: 1, reason: "badOp", error: "unknown op \(req.op)")
        return done()
    }
    guard let bid = req.app, !bid.isEmpty else {
        respond(req.id, code: 1, reason: "badRequest", error: "missing app bundle id")
        return done()
    }
    guard let appURL = NSWorkspace.shared.urlForApplication(withBundleIdentifier: bid) else {
        respond(req.id, code: 1, reason: "appNotFound", error: "app not found: \(bid)")
        return done()
    }

    let kind = req.kind ?? "uti"
    let value = req.value ?? ""

    if kind == "url_scheme" {
        NSWorkspace.shared.setDefaultApplication(at: appURL, toOpenURLsWithScheme: value) { err in
            if let e = err as NSError? {
                respondCancelOrFail(req.id, e)
            } else {
                respond(req.id, code: 0, reason: nil)
            }
            done()
        }
        return
    }

    guard let contentType = resolveContentType(kind: kind, value: value) else {
        respond(req.id, code: 1, reason: "unsupportedType", error: "cannot resolve \(kind):\(value)")
        return done()
    }
    NSWorkspace.shared.setDefaultApplication(at: appURL, toOpen: contentType) { err in
        if let e = err as NSError? {
            respondCancelOrFail(req.id, e)
        } else {
            respond(req.id, code: 0, reason: nil)
        }
        done()
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.accessory)

DispatchQueue.global(qos: .userInitiated).async {
    while let line = readLine(strippingNewline: true) {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        if trimmed.isEmpty { continue }
        guard let data = trimmed.data(using: .utf8),
              let req = try? JSONDecoder().decode(Request.self, from: data) else {
            DispatchQueue.main.async {
                writeLine("{\"id\":0,\"ok\":false,\"code\":1,\"reason\":\"badJson\"}")
            }
            continue
        }
        DispatchQueue.main.async {
            pending += 1
            handle(req) { finish() }
        }
    }
    // stdin 关闭：等在途请求结束后退出。
    DispatchQueue.main.async {
        inputClosed = true
        if pending <= 0 {
            exit(0)
        }
    }
}

app.run()

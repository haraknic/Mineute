import Foundation

/// Match Mineute's IPv4 listener and host port range without accepting
/// ambiguous URL syntax or letting credentials become a saved address.
struct MineuteHost: Identifiable, Hashable {
    let url: URL
    var id: String { url.absoluteString }
    var isGlobal: Bool { url.scheme == "https" }

    init?(_ input: String) {
        let raw = input.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let address = raw.contains("://") ? raw : "http://" + raw
        guard address.utf8.allSatisfy({ $0 < 128 }),
              let parts = URLComponents(string: address),
              let scheme = parts.scheme, scheme == "http" || scheme == "https",
              let host = parts.host, let port = parts.port, (1024...65535).contains(port),
              parts.user == nil, parts.password == nil, parts.query == nil, parts.fragment == nil,
              parts.path.isEmpty || parts.path == "/" else { return nil }

        let canonical = "\(scheme)://\(host):\(port)"
        guard address == canonical || address == canonical + "/",
              let url = URL(string: canonical + "/") else { return nil }

        let labels = host.components(separatedBy: ".")
        if host.allSatisfy({ $0.isNumber || $0 == "." }) {
            let bytes = labels.compactMap { UInt8($0) }
            guard bytes.count == 4, bytes.map({ String($0) }) == labels else { return nil }
            let local = bytes[0] == 10 ||
                (bytes[0] == 172 && (16...31).contains(bytes[1])) ||
                (bytes[0] == 192 && bytes[1] == 168)
            guard local || scheme == "https" else { return nil }
        } else {
            guard scheme == "https", host.count <= 253, labels.count >= 2,
                  labels.last?.contains(where: { $0.isLetter }) == true,
                  labels.allSatisfy({ label in
                      (1...63).contains(label.count) && label.first != "-" && label.last != "-" &&
                      label.allSatisfy { $0.isLetter || $0.isNumber || $0 == "-" }
                  }) else { return nil }
        }
        self.url = url
    }

    /// The player is a single page. Assets and WebSockets are loaded separately by WebKit.
    func allowsNavigation(to candidate: URL?) -> Bool {
        guard let candidate else { return false }
        return candidate.absoluteString == url.absoluteString
    }
}

import Foundation

struct Preset: Codable, Identifiable {
    let name: String
    let address: String
    var id: String { address }

    static func saving(_ host: MineuteHost, name: String, in presets: [Preset]) -> [Preset] {
        let label = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let previous = presets.first { $0.id == host.id }
        let updated = Preset(
            name: label.isEmpty ? (previous?.name ?? "") : String(label.prefix(64)),
            address: host.id
        )
        return [updated] + presets.filter { $0.id != host.id }
    }
}

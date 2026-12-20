import XCTest
@testable import MineuteHosts

final class MineuteHostTests: XCTestCase {
    func testBlankPresetUpdateRetainsLabelAndDeduplicatesAliases() throws {
        let host = try XCTUnwrap(MineuteHost("192.168.1.17:9019"))
        let alias = try XCTUnwrap(MineuteHost("http://192.168.1.17:9019/"))
        let another = try XCTUnwrap(MineuteHost("https://home.example:9019"))
        let original = Preset.saving(host, name: " Gaming PC ", in: [])
        let both = Preset.saving(another, name: "Global", in: original)
        let updated = Preset.saving(alias, name: "  \n", in: both)
        XCTAssertEqual(updated.map(\.id), [host.id, another.id])
        XCTAssertEqual(updated.map(\.name), ["Gaming PC", "Global"])
        let renamed = Preset.saving(host, name: "Bedroom", in: updated)
        XCTAssertEqual(renamed.map(\.name), ["Bedroom", "Global"])
    }

    func testLocalSubnets() {
        for value in ["10.0.0.1:1024", "172.16.1.1:9019", "172.31.0.1:65535", "192.168.1.20:9019"] {
            let host = MineuteHost(value)
            XCTAssertEqual(host?.id, "http://" + value + "/")
            XCTAssertEqual(host?.isGlobal, false)
            XCTAssertEqual(MineuteHost("  http://" + value + "/ "), host)
        }
    }

    func testRejectsInvalidAddresses() {
        for input in ["", "10.0.0.1", "10.0.0.1:0", "10.0.0.1:1023", "10.0.0.1:65536",
                      "172.15.0.1:9019", "172.32.0.1:9019", "192.169.0.1:9019",
                      "127.0.0.1:9019", "8.8.8.8:9019", "http://example.org:9019",
                      "10.1:9019", "010.1.1.1:9019", "10.1.1.300:9019",
                      "https://user:secret@example.org:9019", "https://example.org:9019/?secret",
                      "https://example.org:9019/#foo", "https://example.org:9019/play",
                      "https://bad..example:9019", "file:///tmp/host", "javascript:alert(1)"] {
            XCTAssertNil(MineuteHost(input), input)
        }
    }

    func testOnlyApprovedRootCanNavigate() throws {
        let host = try XCTUnwrap(MineuteHost("HTTPS://Home.Example:9019"))
        XCTAssertTrue(host.isGlobal)
        XCTAssertTrue(host.allowsNavigation(to: URL(string: "https://home.example:9019/")))
        XCTAssertFalse(host.allowsNavigation(to: nil))
        for candidate in ["https://home.example:9019/login", "https://home.example:9020/",
                          "http://home.example:9019/", "https://other.example:9019/",
                          "https://home.example:9019/?next=evil", "file:///tmp/page"] {
            XCTAssertFalse(host.allowsNavigation(to: URL(string: candidate)), candidate)
        }
    }
}

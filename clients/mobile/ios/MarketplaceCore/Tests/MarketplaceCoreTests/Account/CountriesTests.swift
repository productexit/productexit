import Foundation
import Testing
@testable import MarketplaceCore

@Suite struct CountriesTests {
    @Test func matchTheWebsCountries() throws {
        let file = repository.appending(path: "clients/web/src/features/auth/countries.ts")
        let source = try String(contentsOf: file, encoding: .utf8)
        let web = source.matches(of: /\{ code: '([A-Z]{2})', name: (?:'([^']*)'|"([^"]*)") \}/)
            .map { Country(code: String($0.1), name: String($0.2 ?? $0.3 ?? "")) }
        #expect(web.count == 250)
        #expect(Countries.all == web)
    }

    @Test func startsOnTheDevicesRegionWhenItIsOnTheList() {
        #expect(Countries.named("FR")?.name == "France")
        #expect(Countries.named("001") == nil) // "World", which a device can be set to
        #expect(Countries.named(nil) == nil)
    }

    @Test(arguments: [
        ("", 250, "AF"), ("  ", 250, "AF"), ("cote d'iv", 1, "CI"), ("côte d’iv", 1, "CI"), ("ALAND", 1, "AX"),
        ("usa", 1, "US"), ("uk", 2, "GB"), ("states united", 2, "US"), ("democratic rep", 1, "CD"), ("zzz", 0, nil),
    ])
    func search(_ text: String, _ count: Int, _ first: String?) {
        let found = Countries.matching(text)
        #expect(found.count == count, "\(found.map(\.name))")
        #expect(found.first?.code == first)
    }
}

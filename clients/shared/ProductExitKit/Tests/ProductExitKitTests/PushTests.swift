import Foundation
import Testing
@testable import ProductExitKit

/// The rules both apps share are tested with the marketplace's (MarketplaceCore, PushRegistrationTests).
struct PushTests {
    private func profile(_ entitlements: String) -> Data {
        Data([0x30, 0x82, 0xFF]) + Data("""
        <?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>Name</key><string>x</string>
        <key>Entitlements</key><dict>\(entitlements)</dict></dict></plist>
        """.utf8) + Data([0x00, 0xA0])
    }

    /// A Release build installed from Xcode still gets sandbox tokens.
    @Test func theProfileSaysWhichTokensTheAppGets() {
        #expect(PushEnvironment.ofProfile(profile("<key>aps-environment</key><string>development</string>")) == .sandbox)
        #expect(PushEnvironment.ofProfile(profile("<key>aps-environment</key><string>production</string>")) == .production)
        #expect(PushEnvironment.ofProfile(nil) == .production) // from the App Store
        #expect(PushEnvironment.ofProfile(Data("nonsense".utf8)) == .production)
    }
}

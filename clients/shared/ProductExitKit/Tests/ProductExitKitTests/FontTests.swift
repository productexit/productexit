import CoreText
import Testing
@testable import ProductExitKit

@Suite struct FontTests {
    /// A font that isn't found silently becomes the system font.
    @Test(arguments: BrandFonts.names) func isBundled(_ name: String) {
        #expect(BrandFonts.registered)
        #expect(CTFontCopyPostScriptName(CTFontCreateWithName(name as CFString, 12, nil)) as String == name)
    }
}

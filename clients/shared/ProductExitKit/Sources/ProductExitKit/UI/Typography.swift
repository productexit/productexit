import CoreText
import SwiftUI

/// The web's typefaces, Inter and JetBrains Mono, bundled with the package. Sizes follow Dynamic Type.
public enum BrandFonts {
    public enum Weight: String, CaseIterable, Sendable {
        case regular = "Regular", medium = "Medium", semibold = "SemiBold", bold = "Bold", extraBold = "ExtraBold"
    }

    public enum MonoWeight: String, CaseIterable, Sendable {
        case regular = "Regular", medium = "Medium"
    }

    static let names = Weight.allCases.map { "PEInter-\($0.rawValue)" } + MonoWeight.allCases.map { "PEMono-\($0.rawValue)" }

    /// Once per launch, on first use. A font that fails to register shows as the system font.
    static let registered: Bool = {
        let urls = names.compactMap { Bundle.module.url(forResource: $0, withExtension: "ttf", subdirectory: "Fonts") }
        assert(urls.count == names.count, "A bundled font is missing.")
        return urls.reduce(true) { CTFontManagerRegisterFontsForURL($1 as CFURL, .process, nil) && $0 }
    }()
}

extension Font {
    /// Inter at `size`, growing with the person's text size like `style`.
    public static func pe(_ size: CGFloat, _ weight: BrandFonts.Weight = .regular, relativeTo style: TextStyle = .body) -> Font {
        _ = BrandFonts.registered
        return .custom("PEInter-\(weight.rawValue)", size: size, relativeTo: style)
    }

    /// JetBrains Mono, for figures, tags and eyebrows.
    public static func peMono(_ size: CGFloat, _ weight: BrandFonts.MonoWeight = .regular, relativeTo style: TextStyle = .body) -> Font {
        _ = BrandFonts.registered
        return .custom("PEMono-\(weight.rawValue)", size: size, relativeTo: style)
    }

    public static var peBody: Font { .pe(16) }
    public static var peSmall: Font { .pe(14, relativeTo: .subheadline) }
    public static var peCaption: Font { .pe(12, relativeTo: .caption) }
}

extension View {
    /// The web's `font-display`: heavy and tightly set. For a screen's main heading.
    public func displayStyle(_ size: CGFloat = 36) -> some View {
        font(.pe(size, .extraBold, relativeTo: .largeTitle)).tracking(-size * 0.035)
    }

    /// A heading inside a screen.
    public func headingStyle(_ size: CGFloat = 20) -> some View {
        font(.pe(size, .bold, relativeTo: .title3)).tracking(-size * 0.02)
    }
}

/// Small spaced capitals above a heading.
public struct Eyebrow: View {
    private let text: String

    public init(_ text: String) { self.text = text }

    public var body: some View {
        Text(text.uppercased())
            .font(.peMono(12, relativeTo: .caption))
            .tracking(2.2)
            .accessibilityLabel(text)
    }
}

/// A screen's heading, with a line under it.
public struct PageTitle: View {
    private let title: String
    private let subtitle: String?

    public init(_ title: String, subtitle: String? = nil) {
        self.title = title
        self.subtitle = subtitle
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title).displayStyle().foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
            if let subtitle { Text(subtitle).font(.peBody).foregroundStyle(Color.peTextSecondary) }
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

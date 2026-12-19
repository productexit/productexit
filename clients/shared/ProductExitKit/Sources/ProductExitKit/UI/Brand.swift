import SwiftUI

extension Color {
    /// Links, icons and the app tint. Lighter in dark mode, so it stays readable.
    public static let brand = Color(light: 0x5B2FE0, dark: 0xB8A6FD)
    /// Behind white text, in both modes.
    public static let brandFill = Color(light: 0x5B2FE0, dark: 0x5B2FE0)
    public static let brandPressed = Color(light: 0x4C22C9, dark: 0x4C22C9)
    public static let brandInk = Color(light: 0x16141F, dark: 0xF4F1FF)
    /// A soft background.
    public static let brandTint = Color(light: 0xF4F1FF, dark: 0x2A2736)

    // The web's palette. Dark mode, which the web doesn't have, is built on its ink.
    /// Headings and main text.
    public static let peInk = brandInk
    /// Body text beside a heading. (slate-600)
    public static let peTextSecondary = Color(light: 0x475569, dark: 0xB4B0C2)
    /// Labels and captions. (slate-500)
    public static let peTextMuted = Color(light: 0x64748B, dark: 0x9C97AC)
    /// Behind everything. (slate-50)
    public static let pePage = Color(light: 0xF8FAFC, dark: 0x110F18)
    /// Cards and bars.
    public static let peSurface = Color(light: 0xFFFFFF, dark: 0x1C1926)
    /// A tray inside a card. (slate-50)
    public static let peInset = Color(light: 0xF8FAFC, dark: 0x262232)
    /// Hairlines. (slate-200)
    public static let peBorder = Color(light: 0xE2E8F0, dark: 0x353042)
    /// Around inputs and outlined buttons. (slate-300)
    public static let peBorderStrong = Color(light: 0xCBD5E1, dark: 0x4A4459)
    /// The dark hero, in both modes.
    public static let peHero = Color(light: 0x16141F, dark: 0x16141F)
    public static let peHeroAccent = Color(light: 0xB8A6FD, dark: 0xB8A6FD)
    public static let peHeroText = Color(light: 0xCBD5E1, dark: 0xCBD5E1)
    public static let peDanger = Color(light: 0xB91C1C, dark: 0xFCA5A5)
    public static let peDangerTint = Color(light: 0xFEF2F2, dark: 0x3A1A1F)
    public static let peDangerBorder = Color(light: 0xFECACA, dark: 0x6B2A31)
    public static let peSuccess = Color(light: 0x047857, dark: 0x6EE7B7)

    init(light: UInt32, dark: UInt32) {
        #if canImport(UIKit)
        self.init(uiColor: UIColor { UIColor(Color(rgb: $0.userInterfaceStyle == .dark ? dark : light)) })
        #else
        self.init(nsColor: NSColor(name: nil) {
            NSColor(Color(rgb: $0.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? dark : light))
        })
        #endif
    }

    private init(rgb: UInt32) {
        self.init(
            .sRGB,
            red: Double(rgb >> 16 & 0xFF) / 255, green: Double(rgb >> 8 & 0xFF) / 255, blue: Double(rgb & 0xFF) / 255
        )
    }
}

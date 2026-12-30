import AdminCore
import Observation
import ProductExitKit
import SwiftUI

/// What every screen needs: who is signed in, and the way to the server.
@MainActor
struct AdminEnvironment {
    let model: SessionModel
    let user: User
    let pins: PinnedSections
    let client: APIClient

    init(model: SessionModel, user: User, pins: PinnedSections) {
        self.model = model
        self.user = user
        self.pins = pins
        client = model.client
    }

    var role: PlatformRole { user.platformRole }
    /// The server enforces it. This only leaves out what it would refuse.
    var isAdmin: Bool { role == .admin }
}

/// Counts the changes made in this app, so a list can tell that it is out of date.
@MainActor
@Observable
final class ChangeLog {
    private(set) var count = 0
    func record() { count += 1 }

    /// Alerts tapped for the screen already open, which then loads again.
    private(set) var alerts = 0
    func alertTapped() { alerts += 1 }
}

typealias Reload = @MainActor () async -> Void

extension Date {
    /// "Dec 5, 2026"
    var day: String { formatted(date: .abbreviated, time: .omitted) }
    /// "Dec 5, 2026 at 3:04 PM"
    var moment: String { formatted(date: .abbreviated, time: .shortened) }
}

extension Money {
    /// Without ".00".
    var short: String { formatted(trimZeroFraction: true) }
}

extension Color {
    /// Text on `peInk`.
    static let onInk = adaptive(0xFFFFFF, 0x16141F)
    static let goodTint = adaptive(0xECFDF5, 0x12332A)
    static let warningTint = adaptive(0xFFFBEB, 0x3A2E12)
    /// Behind white text.
    static let countFill = adaptive(0xB91C1C, 0xB91C1C)

    private static func adaptive(_ light: UInt32, _ dark: UInt32) -> Color {
        Color(uiColor: UIColor { traits in
            let rgb = traits.userInterfaceStyle == .dark ? dark : light
            return UIColor(red: CGFloat(rgb >> 16 & 0xFF) / 255, green: CGFloat(rgb >> 8 & 0xFF) / 255, blue: CGFloat(rgb & 0xFF) / 255, alpha: 1)
        })
    }
}

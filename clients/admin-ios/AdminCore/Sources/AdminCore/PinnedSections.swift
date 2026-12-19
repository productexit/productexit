import Foundation
import Observation
import ProductExitKit

/// The sections someone keeps at the top of Browse, on this device.
@MainActor
@Observable
public final class PinnedSections {
    public static let key = "pinnedSections"

    public private(set) var sections: [AdminSection]
    @ObservationIgnored private let defaults: UserDefaults

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        sections = (defaults.stringArray(forKey: Self.key) ?? []).compactMap(AdminSection.init)
    }

    public func visible(to role: PlatformRole) -> [AdminSection] { sections.filter { $0.isVisible(to: role) } }

    public func toggle(_ section: AdminSection) {
        if let index = sections.firstIndex(of: section) { sections.remove(at: index) } else { sections.append(section) }
        defaults.set(sections.map(\.rawValue), forKey: Self.key)
    }
}

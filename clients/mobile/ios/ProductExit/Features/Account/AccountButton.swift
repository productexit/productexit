import ProductExitKit
import SwiftUI

extension EnvironmentValues {
    /// Whether the account is open, over whichever tab is showing.
    @Entry var isAccountOpen: Binding<Bool> = .constant(false)
}

extension View {
    /// The bar above a tab's first screen: the logo, and the way to the account.
    func tabHeader() -> some View { brandHeader { AccountButton() } }

    /// With more beside the account, such as a menu.
    func tabHeader(@ViewBuilder beside: () -> some View) -> some View {
        let beside = beside()
        return brandHeader {
            HStack(spacing: 4) {
                beside
                AccountButton()
            }
        }
    }
}

/// The person's photo, at the top of every tab.
struct AccountButton: View {
    @Environment(SessionModel.self) private var session
    @Environment(\.isAccountOpen) private var isAccountOpen

    var body: some View {
        Button { isAccountOpen.wrappedValue = true } label: {
            Group {
                if let user = session.user {
                    ProfileAvatar(user: user, size: 32)
                } else {
                    Image(systemName: "person.crop.circle").font(.title2).foregroundStyle(Color.peInk)
                }
            }
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge) // the bar has no room for more
            .frame(minWidth: 44, minHeight: 44)
            .contentShape(.rect)
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Account")
        .accessibilityValue(session.user?.displayName ?? "")
    }
}

/// Someone's photo, or their initials. Decorative: the name is always beside it.
struct ProfileAvatar: View {
    private let name: String
    private let photo: String
    @ScaledMetric private var size: CGFloat
    private let baseSize: CGFloat
    @Environment(\.apiBaseURL) private var baseURL

    init(user: User, size: CGFloat) { self.init(name: user.displayName, photo: user.avatarUrl, size: size) }

    /// - Parameter photo: the address the server gives, or empty.
    init(name: String, photo: String, size: CGFloat) {
        self.name = name
        self.photo = photo
        baseSize = size
        _size = ScaledMetric(wrappedValue: size)
    }

    var body: some View {
        Group {
            if !photo.isEmpty, let url = URL(string: photo, relativeTo: baseURL) {
                AsyncImage(url: url) { phase in
                    if let image = phase.image { image.resizable().scaledToFill() } else { initials }
                }
            } else {
                initials
            }
        }
        .frame(width: size, height: size)
        .clipShape(.circle)
        .accessibilityHidden(true)
    }

    private var initials: some View { InitialsAvatar(name, size: baseSize) }
}

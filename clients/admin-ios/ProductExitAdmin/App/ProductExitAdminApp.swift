import AdminCore
import ProductExitKit
import SwiftUI

@main
struct ProductExitAdminApp: App {
    @State private var model = SessionModel(
        configuration: .fromMainBundle(),
        keychainService: "com.productexit.admin",
        rejecting: { StaffAccess.rejection(for: $0) }
    )

    init() { DocumentButton.discardAll() }

    var body: some Scene {
        WindowGroup {
            RootView(model: model)
                .tint(.brand)
        }
    }
}

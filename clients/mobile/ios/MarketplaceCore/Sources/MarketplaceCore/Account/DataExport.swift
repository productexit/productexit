import Foundation
import Observation
import ProductExitKit

/// A copy of everything Product Exit holds about the person: asked for once a day, built in a few minutes, kept for a week.
@MainActor
@Observable
public final class DataExport {
    public enum Step: Equatable, Sendable {
        case none
        case building
        /// A ZIP, to hand to the share sheet.
        case ready(URL)
        /// They have put it somewhere, and it is no longer here. `fetchAgain()` brings it back.
        case shared
        /// It is ready, and couldn't be kept here. The same goes for this.
        case unstored
    }

    public private(set) var step = Step.none
    public private(set) var isWorking = false
    public private(set) var notice: String?
    /// Theirs, which asking takes.
    public var password = ""

    @ObservationIgnored private let session: SessionModel
    @ObservationIgnored private let api: AccountAPI
    @ObservationIgnored private let userID: String
    @ObservationIgnored private let defaults: UserDefaults
    @ObservationIgnored private let folder: URL

    /// - Parameter defaults: remembers which copy was asked for, so they can leave while it is built.
    public convenience init(session: SessionModel, user: User, defaults: UserDefaults = .standard) {
        self.init(session: session, user: user, defaults: defaults, folder: Self.folder)
    }

    init(session: SessionModel, user: User, defaults: UserDefaults, folder: URL) {
        self.session = session
        self.defaults = defaults
        self.folder = folder
        api = AccountAPI(client: session.client)
        userID = user.id
        if exportID != nil { step = .building }
    }

    private var exportID: String? {
        get { defaults.string(forKey: "dataExport.\(userID)") }
        set { defaults.set(newValue, forKey: "dataExport.\(userID)") }
    }

    public func request() async {
        guard !isWorking, step == .none || step == .shared else { return }
        guard !password.isEmpty else { return notice = "Enter your password." }
        isWorking = true
        defer { isWorking = false }
        notice = nil
        do {
            exportID = try await api.requestExport(password: password)
            password = ""
            step = .building
        } catch is CancellationError {
        } catch where error.code == .rateLimited {
            let hours = max(1, Int((Double((error as? APIError)?.retryAfter ?? 3600) / 3600).rounded(.up)))
            notice = "You asked for a copy recently. You can ask for another in \(hours == 1 ? "an hour" : "\(hours) hours"). "
                + "The one you asked for comes by email when it's ready."
        } catch {
            notice = error.userMessage
        }
    }

    /// Asks whether it is ready until it is, then fetches it. Run it while the screen is open and `step` is `.building`.
    public func watch() async { await watch { try await Task.sleep(for: $0) } }

    func watch(sleep: @MainActor (Duration) async throws -> Void) async {
        while step == .building, let id = exportID {
            do {
                let answer = try await api.export(id)
                guard !Task.isCancelled, session.user?.id == userID else { return }
                notice = nil
                if case .file(let data) = answer { return store(data) }
            } catch is CancellationError {
                return
            } catch let error as APIError where error.code == .notFound || error.code == "EXPORT_FAILED" {
                exportID = nil
                step = .none
                return notice = error.message
            } catch {
                notice = "Still trying. \(error.userMessage)"
            }
            guard (try? await sleep(.seconds(5))) != nil, !Task.isCancelled else { return }
        }
    }

    /// They have saved it or sent it on.
    public func shared() {
        removeFile()
        step = .shared
    }

    /// Fetches it once more.
    public func fetchAgain() {
        guard step == .shared || step == .unstored else { return }
        notice = nil
        step = exportID == nil ? .none : .building
    }

    /// Call when the screen goes. It is fetched again if they come back.
    public func leave() {
        removeFile()
        if case .ready = step { step = .building }
    }

    // MARK: The file

    private nonisolated static var folder: URL { FileManager.default.temporaryDirectory.appending(path: "data-export") }

    /// Call at launch: the app may have been closed while a copy was here.
    public nonisolated static func removeLeftovers() { try? FileManager.default.removeItem(at: folder) }

    private func store(_ data: Data) {
        removeFile()
        let file = folder.appending(path: "productexit-export.zip")
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
            try data.write(to: file, options: ProtectedWrite.options)
            step = .ready(file)
        } catch {
            removeFile()
            step = .unstored
            notice = "Your copy is ready, but this device couldn't hold it. Free up some space, then try again."
        }
    }

    private func removeFile() { try? FileManager.default.removeItem(at: folder) }
}

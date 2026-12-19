import Foundation
import Observation
import ProductExitKit

/// The signup form: what they typed, what is wrong with it, and the Terms they agree to. Make one per sheet.
@MainActor
@Observable
public final class SignupForm {
    /// In the order they appear.
    public enum Field: CaseIterable, Sendable {
        case displayName, email, password, country, eligibility, agreement

        public var takesTyping: Bool { self == .displayName || self == .email || self == .password }
    }

    /// What is in force, which the server must be told they agreed to. Nil when it has none.
    public struct Documents: Sendable {
        public let terms: LegalSummary?
        public let privacy: LegalSummary?
    }

    public var displayName = "" { didSet { if displayName != oldValue { problems[.displayName] = nil } } }
    public var email = "" {
        didSet {
            guard email != oldValue else { return }
            problems[.email] = nil
            suggestsLogin = false
        }
    }
    public var password = "" { didSet { if password != oldValue { problems[.password] = nil } } }
    /// Starts empty: the sanctions check relies on it, so they must choose it.
    public var country: Country? { didSet { if country != nil { problems[.country] = nil } } }
    public var isEligible = false { didSet { if isEligible { problems[.eligibility] = nil } } }
    /// To the versions in `documents`, and no others.
    public var hasAgreed = false { didSet { if hasAgreed { problems[.agreement] = nil } } }

    /// What to fix, next to each field. Empty until they submit; each goes when its field changes.
    public private(set) var problems: [Field: String] = [:]
    /// What went wrong with the whole thing.
    public private(set) var notice: String?
    /// They have, or may have, an account with this email.
    public private(set) var suggestsLogin = false
    public let botCheck = BotCheck()

    private let session: SessionModel
    private var loader: Loader<Documents>
    /// An address that was sent without a clear answer, so it may have an account now.
    @ObservationIgnored private var unconfirmedEmail: String?
    @ObservationIgnored private var hasLoadedBotCheck = false
    private var isSubmitting = false

    public init(session: SessionModel) {
        self.session = session
        loader = Self.loader(session.client)
    }

    public static let closedTitle = "You can't create an account right now"

    public var firstProblem: Field? { Field.allCases.first { problems[$0] != nil } }
    /// What VoiceOver says when a try fails.
    public var announcement: String? {
        guard let first = firstProblem, let problem = problems[first] else { return notice ?? botCheck.problem }
        return problems.count == 1 ? problem : "\(problems.count) things to fix. \(problem)"
    }
    public private(set) var isReloading = false
    /// What came of trying again while signup is closed, when it still is.
    public private(set) var reloadNotice: String?
    public var isWorking: Bool { isSubmitting || session.isWorking }
    public var documents: Loadable<Documents> { loader.state }
    /// The server has no Terms or no Privacy Policy in force, so it refuses every signup.
    public var isClosed: Bool {
        guard let documents = documents.value else { return false }
        return documents.terms == nil || documents.privacy == nil
    }
    /// Worth not losing to a stray swipe.
    public var hasEntries: Bool { !displayName.isEmpty || !password.isEmpty }

    /// Call whenever the form appears. It also does when a screen on top of it closes, so this loads only what is missing.
    public func load() async {
        let hadDocuments = documents.value != nil
        async let loaded: Void = loader.loadIfNeeded()
        if !hasLoadedBotCheck {
            hasLoadedBotCheck = true
            // Its own task: opening another screen cancels the view's, and the check would stay at "loading".
            await Task { await botCheck.load(from: session.client) }.value
        }
        await loaded
        if !hadDocuments { problems[.agreement] = nil } // it was about loading
    }

    /// For "Try again", when the documents didn't load or there were none.
    public func reload() async {
        guard !isReloading else { return }
        isReloading = true
        defer { isReloading = false }
        reloadNotice = nil
        problems[.agreement] = nil
        await loader.load()
        if isClosed { reloadNotice = loader.reloadError ?? "Nothing has changed yet. Try again later." }
    }

    /// Creates the account and signs in to it, or says why not in `problems`, `notice` or the bot check.
    public func submit() async {
        guard !isWorking else { return }
        isSubmitting = true
        defer { isSubmitting = false }
        notice = nil
        suggestsLogin = false
        problems = check()
        guard problems.isEmpty, let country, let terms = documents.value?.terms, let privacy = documents.value?.privacy,
              botCheck.allowsSubmit()
        else { return }
        let email = EmailAddress.cleaned(email)
        do {
            try await session.signUp(Signup(
                displayName: trimmedName, email: email, password: password, acceptedTermsVersion: terms.version,
                acceptedPrivacyVersion: privacy.version, country: country.code, eligibilityAttested: isEligible,
                turnstileToken: botCheck.token
            ))
        } catch {
            await handle(error, email: email)
        }
        botCheck.reset() // a token works once
    }

    // MARK: Plumbing

    private var trimmedName: String { displayName.trimmingCharacters(in: .whitespacesAndNewlines) }

    /// The server's own rules, which count Unicode scalars.
    private func check() -> [Field: String] {
        var problems: [Field: String] = [:]
        if trimmedName.isEmpty {
            problems[.displayName] = "Enter the name other people will see."
        } else if trimmedName.unicodeScalars.count > 80 {
            problems[.displayName] = "Use at most 80 characters."
        }
        problems[.email] = EmailAddress.problem(with: EmailAddress.cleaned(email))
        if password.unicodeScalars.count < 12 {
            problems[.password] = "Use at least 12 characters."
        } else if password.unicodeScalars.count > 256 {
            problems[.password] = "Use at most 256 characters."
        }
        if country == nil { problems[.country] = "Choose the country you live in." }
        if !isEligible { problems[.eligibility] = "Confirm this to create an account." }
        switch documents {
        case .loading: problems[.agreement] = "The Terms are still loading. Try again in a moment."
        case .failed(let message): problems[.agreement] = "The Terms couldn't load, so you can't agree to them yet. \(message)"
        case .loaded: if !hasAgreed { problems[.agreement] = "Agree to the Terms and Privacy Policy to create an account." }
        }
        return problems
    }

    private func handle(_ error: any Error, email: String) async {
        if error is CancellationError { return }
        let error = error as? APIError
        let message = error?.message ?? "Something went wrong. Try again."
        switch error?.code {
        case "TERMS_NOT_ACCEPTED":
            // New ones took effect while the form was open. A new loader, so the old ones can't be agreed to meanwhile.
            hasAgreed = false
            loader = Self.loader(session.client)
            await loader.load()
            if case .failed(let message) = documents {
                problems[.agreement] = "The Terms or Privacy Policy just changed, and the new version couldn't load. \(message)"
            } else if isClosed {
                notice = Self.closedTitle // the form has gone
            } else {
                problems[.agreement] = "The Terms or Privacy Policy just changed. Read the new version, then agree to it."
            }
        case .conflict:
            problems[.email] = unconfirmedEmail == email
                ? "\(message) Your earlier try may have created it: log in with the password you chose." : message
            suggestsLogin = true
        case "OBJECTIONABLE_CONTENT":
            problems[.displayName] = message // the only text signup checks
        case "PASSWORD_BREACHED":
            problems[.password] = message
        default:
            guard let error, error.mayHaveCreatedAccount else { notice = message; return }
            unconfirmedEmail = email
            suggestsLogin = true
            notice = "We didn't get an answer, so your account may have been created. Try again. "
                + "If it says the email is taken, log in with the password you chose."
        }
    }

    private static func loader(_ client: APIClient) -> Loader<Documents> {
        Loader {
            let current = try await LegalAPI(client: client).current()
            return Documents(terms: current.first { $0.kind == .terms }, privacy: current.first { $0.kind == .privacy })
        }
    }
}

extension APIError {
    /// Whether the server may have made the account and only its answer was lost: see `SessionModel.signUp`.
    fileprivate var mayHaveCreatedAccount: Bool {
        switch self {
        case .response(let response):
            // These come from the bot check, before anything is created.
            response.status >= 500 && response.code != "BAD_GATEWAY" && response.code != .unavailable
        case .network(let error):
            // With these it was never sent.
            ![.notConnectedToInternet, .dataNotAllowed, .internationalRoamingOff, .cannotFindHost, .cannotConnectToHost, .dnsLookupFailed]
                .contains(error.code)
        case .decoding, .storage, .sessionChanged: true
        case .invalidRequest: false
        }
    }
}

import Foundation

/// A new account. Never printed: it holds a password.
public struct Signup: Encodable, Sendable {
    public let displayName: String
    public let email: String
    public let password: String
    /// The versions the person agreed to. Anything but the current ones is refused with `TERMS_NOT_ACCEPTED`.
    public let acceptedTermsVersion: Int
    public let acceptedPrivacyVersion: Int
    /// Where they live, as a two-letter ISO 3166 code.
    public let country: String
    /// They confirm they are 18 or older and eligible to use Product Exit. Must be true.
    public let eligibilityAttested: Bool
    /// From the bot check (`BotCheckAction.signup`), when the server has one. It works once.
    public let turnstileToken: String?
    public let referralCode: String?

    public init(
        displayName: String, email: String, password: String, acceptedTermsVersion: Int, acceptedPrivacyVersion: Int,
        country: String, eligibilityAttested: Bool, turnstileToken: String? = nil, referralCode: String? = nil
    ) {
        self.displayName = displayName
        self.email = email
        self.password = password
        self.acceptedTermsVersion = acceptedTermsVersion
        self.acceptedPrivacyVersion = acceptedPrivacyVersion
        self.country = country
        self.eligibilityAttested = eligibilityAttested
        self.turnstileToken = turnstileToken
        self.referralCode = referralCode
    }
}

extension Signup: CustomStringConvertible, CustomDebugStringConvertible, CustomReflectable {
    public var description: String { "Signup" }
    public var debugDescription: String { description }
    public var customMirror: Mirror { Mirror(self, children: [:]) }
}

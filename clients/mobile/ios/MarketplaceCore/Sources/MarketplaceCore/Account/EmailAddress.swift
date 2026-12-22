import Foundation

enum EmailAddress {
    /// Without the spaces around it, or around its @, that typing suggestions leave behind.
    static func cleaned(_ text: String) -> String {
        let text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        return isUnusual(text) ? text : text.replacing(/\s*@\s*/, with: "@")
    }

    /// Catches a slip before sending, and never refuses what the server takes (Go's `mail.ParseAddress`). The link it
    /// emails proves the address.
    static func problem(with email: String) -> String? {
        if email.isEmpty { return "Enter your email address." }
        if isUnusual(email), email.contains("@") { return nil }
        // Words joined by single dots, on both sides.
        let isValid = email.wholeMatch(of: /[^\s@.,;:\\]+(\.[^\s@.,;:\\]+)*@[^\s@.,;:\\]+(\.[^\s@.,;:\\]+)*/) != nil
        return isValid ? nil : "Enter a valid email address."
    }

    /// Quoted, in brackets or with a comment: valid forms with rules of their own, left to the server.
    private static func isUnusual(_ email: String) -> Bool { email.contains { "\"<>()[]".contains($0) } }
}

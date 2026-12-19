import Foundation

enum EmailAddress {
    static func trimmed(_ text: String) -> String { text.trimmingCharacters(in: .whitespacesAndNewlines) }

    /// Catches a slip before sending. The server decides, and the link it emails proves the address.
    static func problem(with email: String) -> String? {
        if email.isEmpty { return "Enter your email address." }
        return email.wholeMatch(of: /[^\s@]+@[^\s@]+/) == nil ? "Enter a valid email address." : nil
    }
}

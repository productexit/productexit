import Foundation

/// How files that hold someone's data are written: on the phone with complete file protection, so they can't be read
/// while it is locked. Elsewhere (the Mac, where the tests run) without it: since macOS 27.3 a plain process gets EPERM
/// for `.completeFileProtection`.
public enum ProtectedWrite {
    /// Atomic, and protected on iOS.
    public static let options = options(.atomic)

    /// `extra`, and protected on iOS.
    public static func options(_ extra: Data.WritingOptions) -> Data.WritingOptions {
        #if os(iOS)
        extra.union(.completeFileProtection)
        #else
        extra
        #endif
    }
}

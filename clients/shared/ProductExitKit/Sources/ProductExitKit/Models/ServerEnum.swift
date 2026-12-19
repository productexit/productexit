/// A string enum from the server. A value this app doesn't know decodes as `unknown` instead of failing.
///
///     public enum ListingStatus: String, ServerEnum { case draft, published, unknown }
public protocol ServerEnum: RawRepresentable, Codable, Hashable, Sendable where RawValue == String {
    static var unknown: Self { get }
}

extension ServerEnum {
    public init(from decoder: any Decoder) throws {
        let text = try decoder.singleValueContainer().decode(String.self)
        self = Self(rawValue: text) ?? .unknown
    }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(rawValue)
    }
}

/// Reads an object whose field names may be spelled "buyerName" or "BuyerName", "assigneeId" or "AssigneeID".
struct AnyCaseContainer {
    private struct Key: CodingKey {
        let stringValue: String
        var intValue: Int? { nil }
        init(stringValue: String) { self.stringValue = stringValue }
        init?(intValue: Int) { nil }
    }

    private let box: KeyedDecodingContainer<Key>
    private let keys: [String: Key]

    init(_ decoder: any Decoder) throws {
        box = try decoder.container(keyedBy: Key.self)
        keys = Dictionary(box.allKeys.map { ($0.stringValue.lowercased(), $0) }, uniquingKeysWith: { first, _ in first })
    }

    private func key(_ name: String) -> Key { keys[name.lowercased()] ?? Key(stringValue: name) }
    func get<T: Decodable>(_ name: String, as type: T.Type = T.self) throws -> T { try box.decode(T.self, forKey: key(name)) }
    func find<T: Decodable>(_ name: String, as type: T.Type = T.self) throws -> T? { try box.decodeIfPresent(T.self, forKey: key(name)) }
}

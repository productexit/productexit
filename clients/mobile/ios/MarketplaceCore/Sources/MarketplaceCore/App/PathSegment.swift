import Foundation

enum PathSegment {
    /// One path segment of an API address, whatever a link or the server put in it: `../me` can't climb.
    static func escaped(_ segment: String) -> String {
        segment.addingPercentEncoding(withAllowedCharacters: .alphanumerics.union(CharacterSet(charactersIn: "-_"))) ?? ""
    }
}

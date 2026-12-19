import Foundation

public enum HTTPMethod: String, Sendable {
    case get = "GET", post = "POST", put = "PUT", patch = "PATCH", delete = "DELETE"
}

struct RequestBuilder: Sendable {
    let configuration: APIConfiguration

    /// - Parameter path: an absolute path such as `/api/v1/listings`, not percent-encoded and without a query.
    func request(
        _ method: HTTPMethod, _ path: String, query: [URLQueryItem] = [], body: (any Encodable)? = nil
    ) throws -> URLRequest {
        let segments = path.split(separator: "/", omittingEmptySubsequences: false)
        guard path.hasPrefix("/"), !path.hasPrefix("//"), !segments.contains("."), !segments.contains("..") else {
            throw APIError.invalidRequest("Bad path.")
        }
        var parts = URLComponents(url: configuration.baseURL, resolvingAgainstBaseURL: false)!
        parts.path = path
        if !query.isEmpty {
            parts.queryItems = query
            // URLComponents leaves "+" alone, and the server reads that as a space.
            parts.percentEncodedQuery = parts.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%2B")
        }
        guard let url = parts.url else { throw APIError.invalidRequest("Bad URL.") }
        var request = URLRequest(url: url)
        request.httpMethod = method.rawValue
        request.httpShouldHandleCookies = false
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let body {
            do {
                request.httpBody = try APIJSON.encoder().encode(body)
            } catch {
                throw APIError.invalidRequest("The request body could not be encoded.")
            }
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        return request
    }
}

import Foundation
import ProductExitKit

extension APIError {
    /// The server may have done what was asked, and only its answer was lost. Any other error means it didn't.
    var mayHaveWorked: Bool {
        switch self {
        case .response(let response): response.status >= 500
        case .network(let error):
            // With these it was never sent.
            ![.notConnectedToInternet, .dataNotAllowed, .internationalRoamingOff, .cannotFindHost, .cannotConnectToHost, .dnsLookupFailed]
                .contains(error.code)
        case .decoding, .storage, .sessionChanged: true
        case .invalidRequest: false
        }
    }
}

extension Error {
    var mayHaveWorked: Bool { (self as? APIError)?.mayHaveWorked ?? false }
    var code: APIErrorCode? { (self as? APIError)?.code }
}

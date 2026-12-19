import AdminCore
import Foundation
import ProductExitKit
import Testing

struct StaffQueuesTests {
    private func queues(_ json: String) throws -> StaffQueues {
        try APIJSON.decoder().decode(StaffQueues.self, from: Data(json.utf8))
    }

    /// Distinct numbers, so a count under the wrong name shows up.
    @Test func decodesEveryCount() throws {
        let queues = try queues("""
            {"pendingReview":1,"openFlags":2,"openDisputes":3,"openReports":4,"openReviewReports":5,
             "boostsToReview":6,"boostsNeedRefund":7,"addedLater":8}
            """)
        #expect(StaffQueue.allCases.map { queues[$0] } == [1, 2, 3, 4, 5, 6, 7])
        #expect(queues.waiting == StaffQueue.allCases)
        #expect(queues.clear.isEmpty)
        #expect(!queues.isAllClear)
    }

    @Test func separatesWhatIsWaiting() throws {
        let queues = try queues("""
            {"pendingReview":0,"openFlags":0,"openDisputes":2,"openReports":0,"openReviewReports":0,
             "boostsToReview":1,"boostsNeedRefund":0}
            """)
        #expect(queues.waiting == [.openDisputes, .boostsToReview])
        #expect(queues.clear == [.pendingReview, .openFlags, .openReports, .openReviewReports, .boostsNeedRefund])
    }

    @Test func allClear() throws {
        let queues = try queues("""
            {"pendingReview":0,"openFlags":0,"openDisputes":0,"openReports":0,"openReviewReports":0,
             "boostsToReview":0,"boostsNeedRefund":0}
            """)
        #expect(queues.isAllClear)
        #expect(queues.clear == StaffQueue.allCases)
    }

    /// Never "all clear" because a count went missing.
    @Test func aMissingCountIsAnError() {
        #expect(throws: DecodingError.self) { try queues(#"{"pendingReview":0}"#) }
    }
}

import Foundation
import Observation
import ProductExitKit

/// The API's `ListingFacets`: what the marketplace's listings are built with.
public struct ListingFacets: Decodable, Hashable, Sendable {
    public struct TechStack: Decodable, Hashable, Sendable {
        public let name: String
        public let count: Int

        public init(name: String, count: Int) {
            self.name = name
            self.count = count
        }
    }

    public let techStacks: [TechStack]

    public init(techStacks: [TechStack]) { self.techStacks = techStacks }
}

extension ListingsAPI {
    /// `GET /api/v1/listings/facets`. Listings in early access count only for Pro buyers.
    public func facets() async throws -> ListingFacets {
        try await client.get("/api/v1/listings/facets")
    }
}

/// What the filter sheet offers, and how many listings the choices in it match before they are applied.
///
/// The sheet calls `show` from `.task(id:)` with its draft: the count follows it, waiting for a pause in typing, and
/// the newest draft wins whatever order the answers arrive in.
@MainActor
@Observable
public final class FilterFacets {
    public typealias LoadFacets = @MainActor () async throws -> ListingFacets
    public typealias LoadAssetTypes = @MainActor () async throws -> [AssetType]
    public typealias Count = @MainActor (ListingFilter) async throws -> Int

    /// Empty until they load, and if they can't: the sheet then offers only the technologies already chosen.
    public private(set) var techStacks: [ListingFacets.TechStack] = []
    /// What can be filtered by as a type. Empty until it loads, and from a server that has no types.
    public private(set) var assetTypes: [AssetType] = []
    /// How many listings the draft matches. Nil while counting, when it couldn't be counted, or when the price
    /// range is the wrong way round.
    public private(set) var count: Int?
    public private(set) var isCounting = false

    /// The sheet's main button: "Show 12 results", or "Show results" until the count is in.
    public var showTitle: String {
        switch count {
        case nil: "Show results"
        case 1: "Show 1 result"
        case let count?: "Show \(count.formatted()) results"
        }
    }

    @ObservationIgnored private let loadFacets: LoadFacets
    @ObservationIgnored private let askAssetTypes: LoadAssetTypes
    @ObservationIgnored private let countListings: Count
    @ObservationIgnored private let debounce: Duration
    @ObservationIgnored private let sleep: @MainActor (Duration) async throws -> Void
    @ObservationIgnored private var wantedPerson: String??
    @ObservationIgnored private var loadedFor: String??
    @ObservationIgnored private var counted: (filter: ListingFilter, personID: String?)?
    @ObservationIgnored private var latest = 0

    public convenience init(
        debounce: Duration = .milliseconds(350), facets: @escaping LoadFacets, assetTypes: @escaping LoadAssetTypes,
        count: @escaping Count
    ) {
        self.init(debounce: debounce, sleep: { try await Task.sleep(for: $0) }, facets: facets, assetTypes: assetTypes, count: count)
    }

    init(
        debounce: Duration = .zero, sleep: @escaping @MainActor (Duration) async throws -> Void,
        facets: @escaping LoadFacets, assetTypes: @escaping LoadAssetTypes = { [] }, count: @escaping Count
    ) {
        self.debounce = debounce
        self.sleep = sleep
        loadFacets = facets
        askAssetTypes = assetTypes
        countListings = count
    }

    /// The sheet opened: an older count may no longer be right.
    public func sheetOpened() {
        latest += 1
        counted = nil
        count = nil
        isCounting = false
    }

    /// The technologies to offer: those listings use, then any already chosen that no listing uses any more, so they
    /// can still be taken off.
    public func techOptions(for filter: ListingFilter) -> [String] {
        var seen = Set<String>()
        return (techStacks.map(\.name) + filter.techStack).filter { seen.insert($0).inserted }
    }

    /// Asked each time the sheet opens, because channels can be switched on or off. A failure keeps what was offered.
    public func loadAssetTypes() async {
        if let types = try? await askAssetTypes() { assetTypes = types }
    }

    /// The types to offer, as slugs: those there are, then any already chosen, so they can still be taken off.
    public func assetTypeOptions(for filter: ListingFilter) -> [String] {
        var seen = Set<String>()
        return (assetTypes.map(\.rawValue) + filter.assetTypes).filter { seen.insert($0).inserted }
    }

    /// Loads the facets once per person (Pro buyers count early-access listings), then counts what `filter` matches.
    public func show(_ filter: ListingFilter, personID: String?) async {
        if wantedPerson != .some(personID) { techStacks = [] }
        wantedPerson = personID
        if loadedFor != .some(personID) {
            // A failure is asked again with the next change: the technologies already chosen are offered meanwhile.
            if let facets = try? await loadFacets(), wantedPerson == .some(personID) {
                techStacks = facets.techStacks
                loadedFor = personID
            }
        }
        await recount(filter, personID: personID)
    }

    private func recount(_ filter: ListingFilter, personID: String?) async {
        if let counted, counted.filter == filter, counted.personID == personID, count != nil { return }
        latest += 1
        let mine = latest
        let typing = counted.map { $0.personID == personID && Self.onlyTyped(from: $0.filter, to: filter) } ?? false
        counted = (filter, personID)
        count = nil
        guard !filter.hasInvalidPriceRange else {
            isCounting = false
            return
        }
        isCounting = true
        do {
            if typing { try await sleep(debounce) }
            try Task.checkCancellation()
            let total = try await countListings(filter)
            guard mine == latest else { return }
            count = total
            isCounting = false
        } catch {
            // Cancelled because the draft changed again, or failed: "Show results" without a number still works.
            guard mine == latest else { return }
            isCounting = false
        }
    }

    /// Only a typed field changed (a price or a percentage): wait for a pause.
    private static func onlyTyped(from old: ListingFilter, to new: ListingFilter) -> Bool {
        var old = old
        old.minPrice = new.minPrice
        old.maxPrice = new.maxPrice
        old.maxChurn = new.maxChurn
        old.minNrr = new.minNrr
        old.minGrowth = new.minGrowth
        old.minMargin = new.minMargin
        return old == new
    }
}

import MarketplaceCore
import ProductExitKit
import SwiftUI

/// On a listing, before an NDA, an offer or a bid: what its seller asks of buyers. Nothing when they ask for nothing.
/// Pass the listing's `buyerRequirements`. It doesn't say whether this buyer meets them: the server decides when they act.
struct RequirementsNotice: View {
    let requirements: ListingBuyerRequirements
    @State private var opened: RequirementAction?
    @Environment(SignInPrompt.self) private var signIn

    var body: some View {
        if let content = ListingRequirements(requirements) {
            VStack(alignment: .leading, spacing: 4) {
                Text(ListingRequirements.title).font(.pe(16, .semibold)).foregroundStyle(Color.peInk).accessibilityAddTraits(.isHeader)
                ForEach(content.items) { item in
                    LinkButton(item.text) { signIn.require { opened = item.action } }
                        .accessibilityHint(item.action.title)
                }
            }
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color.peSurface, in: .rect(cornerRadius: 12))
            .overlay { RoundedRectangle(cornerRadius: 12).strokeBorder(Color.peBorderStrong) }
            .opensRequirement($opened)
        }
    }
}

/// Where an NDA, an offer or a bid was refused for `BUYER_REQUIREMENTS_NOT_MET` or `IDENTITY_REQUIRED`: the server's
/// message, and a button to what's missing. Make it with `Requirements(error:)`; any other error is the form's own.
struct RequirementsFailure: View {
    let requirements: Requirements
    @State private var opened: RequirementAction?

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Label {
                Text(requirements.message).foregroundStyle(Color.peDanger).fixedSize(horizontal: false, vertical: true)
            } icon: {
                Image(systemName: "exclamationmark.circle.fill").foregroundStyle(Color.peDanger).accessibilityHidden(true)
            }
            .font(.peSmall)
            ForEach(requirements.actions) { action in LinkButton(action.title) { opened = action } }
            if let afterwards = requirements.afterwards {
                Text(afterwards).font(.peSmall).foregroundStyle(Color.peTextSecondary)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color.peDangerTint, in: .rect(cornerRadius: 10))
        .opensRequirement($opened)
    }
}

extension View {
    /// Opens Identity or Proof of funds over the screen, in a sheet with a Done button.
    func opensRequirement(_ action: Binding<RequirementAction?>) -> some View { sheet(item: action) { RequirementSheet(action: $0) } }
}

private struct RequirementSheet: View {
    let action: RequirementAction
    @Environment(SessionModel.self) private var session
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            switch action {
            case .verifyIdentity:
                IdentityView(session: session)
                    .toolbar { ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } } }
            case .addProofOfFunds:
                ProofOfFundsView(session: session, isSheet: true) // its own Done, which asks before a statement is lost
            }
        }
    }
}

#Preview("Requirements") {
    let session = SessionModel(configuration: try! APIConfiguration(baseURL: "https://invalid.invalid"), keychainService: "preview")
    let refusal = APIError.response(.init(
        status: 403, code: "BUYER_REQUIREMENTS_NOT_MET", message: "This seller requires a verified identity and proof of funds.",
        missing: ["identity", "proof_of_funds"]
    ))
    let identity = APIError.response(.init(
        status: 403, code: "IDENTITY_REQUIRED", message: "Verify your identity to bid, make an offer or sign a deal of $10,000 or more."
    ))
    ScrollView {
        VStack(spacing: 24) {
            RequirementsNotice(requirements: ListingBuyerRequirements(requireIdentity: true, requireProofOfFunds: true, proofTier: .from50kTo250k))
            RequirementsNotice(requirements: ListingBuyerRequirements(requireIdentity: false, requireProofOfFunds: true))
            if let requirements = Requirements(error: refusal) { RequirementsFailure(requirements: requirements) }
            if let requirements = Requirements(error: identity) { RequirementsFailure(requirements: requirements) }
        }
        .padding(24)
    }
    .background(Color.pePage)
    .font(.peBody)
    .environment(session)
    .environment(SignInPrompt(session: session))
    .tint(.brand)
}

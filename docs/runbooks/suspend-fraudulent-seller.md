# Suspending a fraudulent seller

Roles: suspending and removing listings is admin-only (`requireAdmin`; the role is re-read from the database on each request, and admins need two-factor on). Support staff can read listings, disputes and queues, and add dispute notes.

## 0. Before you act

- Gather the evidence and note the seller's user id, product id and listing id (Admin -> Users, Admin -> Listings).
- Open the listing in Admin -> Listings and check its status, open offers, any deal, and any escrow transaction. The right path depends on those (section 2).
- Decide whether the seller has an **in-flight deal past signing**. If so, read section 3 first: suspension leaves those deals open and flags them, and removal is refused for them.

## 1. Suspend the account

Admin -> Users -> the person -> Suspend (`POST /api/v1/admin/users/{userId}/suspend`, body `{"reason": "..."}`).

What the code does (`AdminService.Suspend`):

- The reason is required, trimmed, and capped in length. **The person receives it by email** (`account_suspended` template), so write it for them: no internal notes, no names of reporters.
- Refused: your own account, an account that is already suspended, and any **admin** (remove their admin role first, `PATCH /admin/users/{userId}`).
- It saves `suspended_at` and `suspension_reason`, **revokes all their refresh tokens**, takes the account out of the market (below), and writes audit `user.suspended` in one transaction. The audit row carries the counts: `removedListings`, `cancelledDeals`, `withdrawnOffers`, `voidedAuctions`, `flaggedDeals`.
- The email is sent after commit. If SMTP is missing or the address is suppressed, the suspension still stands and the response has `emailSent: false` plus `emailError`. In that case contact them another way. A second audit row `user.suspension_email` records whether it was sent.
- Enforcement: login and refresh fail, and every authenticated request fails with `ACCOUNT_SUSPENDED` (the SPA signs them out). Their access token stops working on the next request.

**What suspension does to their market activity** (`suspendMarketActivity`, `service/suspension_cleanup.go`, same transaction):

- **Their listings.** Every `published`, `pending_review`, `ended` and `under_offer` listing is removed by the same code as section 2 with `force`, reason "The seller's account was suspended." (no `listing_removed` email: the suspension email already tells them), and marked `suspension_removed_at`. That declines pending offers (`offer_declined` to each buyer), voids an auction's bids (`auction_cancelled` to the bidders of a live auction), and cancels a deal still in `loi`, `due_diligence` or `awaiting_signatures` (`deal_cancelled` to both parties). Drafts are left alone, as they are not on the market.
- **Deals past signing are not touched.** A listing whose deal is in `awaiting_funding` or later (or `disputed`) stays `under_offer` and the deal carries on, because money may be at Escrow.com. Go to section 3.
- **As a buyer.** The pending row of each of their negotiations is withdrawn (the seller gets `offer_withdrawn`, audit `offer.withdrawn` with `bySuspension`). Their bids on live auctions are voided (`bids.voided_at`, reason `bidder_suspended`) and each auction's high bid and bid count are rebuilt from the remaining bids; the seller gets `bids_voided`, audit `bid.voided`. Their deals as buyer are left open at every stage.
- **Flags.** Every deal still open afterwards, on either side, gets a system listing flag `party_suspended` ("Deal party suspended") on its listing, with the deal id and status. It counts in open flags on `/admin/queues` and shows on the listing in Admin -> Listings. Work each one through section 3 and resolve the flag.

Also check Admin -> Users for linked accounts: new signups from the same company email domain, signup IP or device are flagged as `possible_shill` / referral signals, not blocked.

## 2. Remove a listing by hand

Suspension already removes the seller's live listings. Use this for a listing you want down without suspending, or to re-check one. Admin -> Listings -> the listing -> Remove (`POST /api/v1/admin/listings/{listingId}/remove`). Fields: `reason` (required, 1 to 2000 chars), `notifySeller` (emails the seller `listing_removed` with the reason; leave off if you do not want to tip them off, though the suspension email already tells them), `force`, `platformFault`.

Behaviour of `AdminService.RemoveListing` by listing status:

| Listing status | Result |
|---|---|
| `draft`, `pending_review`, `published`, `ended` | Removed. Pending offers are declined (each buyer gets the `offer_declined` email through the outbox). |
| `under_offer` | Refused unless `force` is true. With force: if the deal is in `awaiting_signatures`, `loi` or `due_diligence`, the deal is cancelled (audit `deal_events` row `cancelled_by_staff`, both parties get `deal_cancelled`: "Product Exit removed the listing"). If the deal is in any later status (for example `awaiting_funding`, `handover_in_progress`, `disputed`), removal is refused with a conflict: use section 3. |
| `removed`, `sold`, others | Refused. A sold listing cannot be removed. |

Other facts:

- The listing becomes `removed` with the reason, the staff id and a timestamp. It stays in the live-slot index, so the seller cannot immediately republish a second copy.
- An auction's bids are **voided** (`bids.voided_at`, reason `listing_removed`; rows are kept because a deal may reference one) and its high bid, high bidder and bid count are cleared. If the auction was live (`published`), each bidder gets one `auction_cancelled` email with their own highest bid. Bidders of an ended auction are not emailed (the winner of a cancelled auction deal gets `deal_cancelled`). A restored auction starts with no bids.
- `platformFault` flags a paid listing plan as refund due; it does not refund. Refund in Stripe by hand. Leave it off for a seller-fault removal such as fraud.
- Restore (`POST .../restore`) returns the listing to `draft` only. The seller must pass readiness and review again to go live.

## 3. Escrow and disputes

- If funds are held at Escrow.com (a deal in `awaiting_funding` with a live transaction, or any later state), **do not use removal**. Open the deal under Admin -> Disputes. Product Exit is only the broker: Escrow.com holds the money and the parties act there. Disputes never move money. `refer_to_escrow` needs a funded deal or a live Escrow.com transaction and leaves the deal `disputed`, and the Escrow.com sync (`markReleased` / `markRefunded`) ends it when Escrow.com disburses to the seller or the buyer.
- `cancel` is refused once the deal is funded. Before funding it cancels the deal (and for an auction deal ends the listing instead of republishing it).
- Add a `parties`-visible dispute note to tell both sides the position (it is emailed to both and shown as "Product Exit support"); use an `internal` note for evidence. Only admins resolve.
- Viewing the deal room through a dispute writes `deal.staff_viewed` to the audit log every time.
- Tell the buyer to raise their own dispute with Escrow.com if the seller will not complete. The buyer should not release or accept inspection on Escrow.com while the dispute is open.
- Suspension does not cancel deals past signing, or any deal where the suspended person is the buyer: the deal continues in the background (escrow sync keeps running) until you resolve it. Each one has an open `party_suspended` flag on its listing; resolve the flag once the dispute is handled.
- A deal where the suspended person is the **buyer** before funding (`loi`, `due_diligence`, `awaiting_signatures`) is flagged, not cancelled, because the seller decides what happens to their listing. Tell the seller (support email): during `loi` or `due_diligence` they can walk away themselves; otherwise they raise a dispute from the deal room and an admin resolves it with `cancel` (before funding), which returns a fixed-price listing to `published`. Staff cannot open a dispute on a party's behalf.

## 4. What to tell the buyer

Buyers with declined offers or a cancelled deal get automatic emails (`offer_declined`, `deal_cancelled`), which are generic. For anyone who has paid, or is mid-deal, write to them yourself (dispute note visible to parties, or support email):

- Say the listing was removed and the deal is cancelled or under review. Do not name the seller as a fraudster and do not share the seller's email or details (the platform never gives the parties each other's contact details).
- Say what happens to their money: held at Escrow.com until the dispute is resolved or the transaction is cancelled and refunded there. Give a time to expect the next update.
- Do not promise a refund amount or date that Escrow.com decides.

## 5. Reinstatement

Admin -> Users -> Reinstate (`POST /api/v1/admin/users/{userId}/reinstate`). It clears the suspension, writes `user.reinstated` (with the previous reason and `restoredListings`), and emails `account_reinstated` (result reports `emailSent` / `emailError`). They must log in again.

Listings: exactly the ones the suspension removed (`suspension_removed_at` set) **and still removed** go back to `draft`, the same as an admin restore (audit `listing.restored` with `viaReinstatement`, `listing_restored` email). **Nothing is republished**: the seller publishes again and readiness and review run afresh. A listing staff removed for another reason, or restored by hand in the meantime, is not touched (a manual restore clears the marker). Everything else stays as the suspension left it: declined and withdrawn offers, voided bids, and cancelled deals are not revived.

## 6. Audit trail to check

Admin -> Audit (`GET /api/v1/admin/audit`, filter by actor, action, entity and date). Expected rows for a full response:

- `user.suspended` (reason and the clean-up counts), then `user.suspension_email` (`sent` true or false with the error)
- `listing.removed` with `reason`, `from`, `forced`, `declinedOffers`, `cancelledDeal`, `voidedBidders`, `notifySeller`, `platformFault`, `bySuspension`
- `offer.withdrawn` (`bySuspension`) and `bid.voided` for the suspended person's own offers and bids
- deal event `cancelled_by_staff` in the deal's history, if a deal was cancelled
- `deal.staff_viewed` for each time staff opened a dispute room
- later: `user.reinstated`, `listing.restored` (`viaReinstatement` for those reinstatement restored)

If a row is missing, the step did not commit. Re-check the listing status in Admin -> Listings before trying again.

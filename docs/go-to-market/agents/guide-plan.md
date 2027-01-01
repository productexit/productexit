# Guide plan: 20 weeks

One guide a week, every Wednesday from 2027-01-06 to 2027-05-19. The content writer (`content-writer.md`) takes the first row that isn't done. The order puts the topics closest to what Product Exit sells first; change it freely, one row per guide.

**Type:** `new` is a new file. `expand` rewrites an existing short guide in place: same file, same slug, so its address and any ranking it has are kept.

A row is done when its `new` file exists on `main`, or its `expand` file has a `date` on or after the row's week. A row is taken when a branch `guides/<slug>` has an open pull request.

| # | Week of | Type | Slug | Title | Main search | Reader |
|---|---|---|---|---|---|---|
| 1 | 2027-01-06 | expand | `how-to-value-a-saas` | How to value a SaaS business | how to value a saas business | Seller |
| 2 | 2027-01-13 | new | `how-to-sell-a-mobile-app` | How to sell a mobile app | how to sell an app | Seller |
| 3 | 2027-01-20 | new | `how-to-buy-a-small-saas-business` | How to buy a small SaaS business | how to buy a saas business | Buyer |
| 4 | 2027-01-27 | new | `how-to-sell-a-chrome-extension` | How to sell a Chrome extension | sell chrome extension | Seller |
| 5 | 2027-02-03 | new | `how-to-sell-a-pre-revenue-product` | How to sell a product with no revenue | sell pre revenue startup | Seller |
| 6 | 2027-02-10 | expand | `preparing-for-due-diligence` | Software due diligence checklist for sellers | saas due diligence checklist | Seller |
| 7 | 2027-02-17 | new | `how-to-transfer-an-app-to-another-developer` | How to transfer an app to another developer account | transfer app to another developer account | Both |
| 8 | 2027-02-24 | new | `questions-to-ask-before-buying-a-saas` | Questions to ask before buying a SaaS business | questions to ask when buying a saas | Buyer |
| 9 | 2027-03-03 | new | `how-to-sell-a-wordpress-plugin` | How to sell a WordPress plugin | sell wordpress plugin business | Seller |
| 10 | 2027-03-10 | new | `arr-mrr-and-profit-multiples` | ARR, MRR and profit multiples explained | saas valuation multiples | Both |
| 11 | 2027-03-17 | new | `how-to-sell-a-shopify-app` | How to sell a Shopify app | sell shopify app | Seller |
| 12 | 2027-03-24 | expand | `asset-sale-vs-share-sale` | Asset sale vs. share sale | asset sale vs share sale | Both |
| 13 | 2027-03-31 | new | `how-to-sell-source-code` | How to sell source code | sell source code | Seller |
| 14 | 2027-04-07 | new | `moving-stripe-subscriptions-to-a-new-owner` | Moving Stripe subscriptions to a new owner | transfer stripe account to new owner | Both |
| 15 | 2027-04-14 | new | `how-to-buy-a-mobile-app` | How to buy a mobile app: what to check first | buy a mobile app | Buyer |
| 16 | 2027-04-21 | new | `how-churn-affects-valuation` | How churn affects what your SaaS is worth | saas churn valuation | Seller |
| 17 | 2027-04-28 | new | `nda-when-selling-a-software-business` | When to use an NDA to sell a software business | nda for selling a business | Seller |
| 18 | 2027-05-05 | new | `letter-of-intent-for-a-software-sale` | The letter of intent in a small software sale | letter of intent to buy a business | Both |
| 19 | 2027-05-12 | new | `seller-notes-and-earnouts` | Seller notes and earnouts in small software sales | seller financing vs earnout | Both |
| 20 | 2027-05-19 | new | `how-to-transfer-a-domain-name-after-a-sale` | How to transfer a domain name after a sale | transfer domain to new owner | Both |

The searches are working guesses from Search Console and search results, not measured volumes. Check the top results for each one before writing (`content-writer.md` §2).

## What each guide must answer

Each list is the minimum. "Start from" names the sources to open first; read the live page before you state what it says.

1. **Value a SaaS.** The sum with a worked example; each factor and which way it moves the price; the same business priced twice, once with high churn; what to do with no revenue; the mistakes owners make. Keep it in step with the worked example on `/valuation` and `internal/valuation`.
2. **Sell a mobile app.** What buyers pay for; store ratings and retention as evidence; selling the app versus the developer account; signing keys, subscriptions and push credentials; removing personal accounts. Start from Apple's "Overview of app transfer" and Google Play's "Transfer apps to a different developer account".
3. **Buy a small SaaS.** Setting a budget that includes running costs; finding listings; the first message; checking revenue, code and traffic; offer, agreements, escrow; the first 30 days.
4. **Sell a Chrome extension.** Weekly users and permissions as value; policy and Manifest version checks; how an item moves to another publisher; telling users; refusing buyers who want the install base for adware. Start from the Chrome Web Store docs on developer.chrome.com.
5. **Sell with no revenue.** What a buyer is really buying; pricing from rebuild cost and real usage; proof to show; what makes a listing credible; when to give it away or close it instead.
6. **Due diligence checklist.** A checklist by area (money, customers, code, legal, accounts, people); what to prepare before listing and what to hold until an offer; how the data room's access levels work.
7. **Transfer an app.** Both stores step by step; what stays (reviews, installs) and what breaks; criteria that block a transfer; order of steps with escrow. Start from Apple's "App transfer criteria" and the same Google page as in 2.
8. **Questions before buying.** 20 to 25 questions grouped by topic, each with what a good answer and a worrying answer look like.
9. **Sell a WordPress plugin.** Free with paid upgrade versus paid only; active installs; licences (GPL) and what is really sold; moving the WordPress.org listing; licence keys and renewals. Start from WordPress.org's "Transferring Your Plugin to a New Owner".
10. **Multiples explained.** ARR, MRR and profit multiples on one example; when buyers use each; converting between them; why quoted multiples differ. Name the source and date of any market range, or leave it out.
11. **Sell a Shopify app.** Installs, reviews and churn; revenue through Shopify billing; moving the app between partner organizations; API version upkeep. Start from Shopify's partner documentation.
12. **Asset or share sale.** What moves in each; contracts and liabilities; tax as a question for an adviser; a table; which fits a side project, a sole trader and a limited company. Name the country for any legal statement.
13. **Sell source code.** Code only versus the whole product; licence versus ownership; checking open-source licences and contractors' rights; pricing; proving it runs without giving it away.
14. **Move Stripe subscriptions.** Changing the account's owner versus moving customers to another account; what customers notice; payouts and tax details; testing before the switch. Start from Stripe's support and migration docs.
15. **Buy a mobile app.** Reading store reviews and rankings; retention and revenue evidence; building the code yourself before paying; SDK and policy risks; what has to transfer. Link `/software-businesses-for-sale/mobile-apps`.
16. **Churn and value.** Customer and revenue churn with a worked example; how churn caps growth; what counts as high for which kind of customer, with a source; what can be improved before a sale.
17. **NDAs.** What one can and can't protect; what to hide before signing; when asking for one scares buyers off; how NDAs work on a listing.
18. **Letter of intent.** What it settles; binding and non-binding parts; exclusivity; when a small sale can skip it; what happens next on Product Exit.
19. **Seller notes and earnouts.** How each works, with numbers; who carries the risk; what to write down; when to refuse. Describe Product Exit's rules only as `AGENTS.md` states them.
20. **Transfer a domain.** Same registrar versus another registrar; locks, codes and waiting periods; DNS and email without downtime; order of steps with escrow. Start from ICANN's transfer pages.

## Left out on purpose

- **YouTube channels:** a lawyer still has to review the transfer wording (`AGENTS.md`, "YouTube channels").
- **A report on Product Exit's own asking prices or sales:** worth doing monthly once there is enough data, from public figures only, by a person.
- **A page per competitor:** `where-to-sell-your-saas` compares them in one place. Re-check its fees every quarter.

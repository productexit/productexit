---
title: "Transferring Stripe, domains and GitHub"
description: "How to hand over the accounts a software business runs on, in the right order, without losing customers or access."
date: 2026-05-01
author: "Product Exit"
tags: [handover, accounts]
---

A software business is mostly its accounts: the payment processor that takes money, the domain customers type, the repository that holds the code. Handing them over in the wrong order is the most common way a sale goes wrong. Plan the handover as a checklist, and agree it with the buyer before completion.

## Stripe

Stripe accounts cannot simply be handed to a new email address. Your options are usually:

- **Transfer the account.** Stripe can move a connected or standalone account to new owners, but this depends on the account type and country. Talk to Stripe before you promise it.
- **Migrate the subscriptions.** The buyer opens their own account and the subscriptions move across. Customers keep paying, but they may need to re-enter a card, so plan a notice to them.

Whichever route you take, do not share your login or two-factor device. Remove your own access once the buyer has theirs. Product Exit's revenue connector is read-only and disconnects when the seller removes it or the access is revoked.

## Domains

The domain is often the most valuable single asset. To move it between registrars:

1. Unlock the domain and ask for the authorisation code.
2. Start the transfer with the buyer's registrar, and approve it from your registrar.
3. Expect a delay. Many registrars lock a domain for 60 days after the registrant changes.

Update DNS records for email and any services that depend on them before the transfer, so nothing stops working during the move.

## GitHub

GitHub lets you transfer a repository to another user or organisation. The buyer should have admin rights on the repository before you transfer it. If the repository is connected to Product Exit's GitHub integration, the handover check confirms that the buyer owns every linked repository, and then unlinks them.

Remember the other places code lives: container images, CI secrets, package registries and deploy keys. Rotate any secret the buyer should not have.

## Checklist

- Agree the list of accounts in the deal room before completion.
- Record who controls each account, now and after handover.
- Move accounts in this order: domain DNS, Stripe, GitHub, then cloud and third-party services.
- Confirm each item in the deal room as it moves.
- Rotate shared credentials once everything has moved.

*This guide is general information. Check each provider's current terms before you start.*

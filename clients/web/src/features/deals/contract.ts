/** Non-compete and post-sale support contract. Keep the wording in step with server/internal/service/handover_contract.go. */
export function handoverContract(product: string, supportDays: number, nonCompeteMonths: number): string {
  const name = product.trim() || 'this product'
  let nonCompete = `The seller is not restricted from competing with ${name}.`
  if (nonCompeteMonths === 1) {
    nonCompete = `For 1 month after the sale is completed, the seller will not create, operate, or acquire a product that competes with ${name}, and will not help someone else do so.`
  } else if (nonCompeteMonths > 1) {
    nonCompete = `For ${nonCompeteMonths} months after the sale is completed, the seller will not create, operate, or acquire a product that competes with ${name}, and will not help someone else do so.`
  }
  let support = `The seller does not owe support after the handover of ${name}.`
  if (supportDays === 1) {
    support = `For 1 day after the buyer confirms the handover, the seller will answer the buyer's reasonable questions about operating ${name}. Support is given in the deal room. It does not include new features or an uptime commitment.`
  } else if (supportDays > 1) {
    support = `For ${supportDays} days after the buyer confirms the handover, the seller will answer the buyer's reasonable questions about operating ${name}. Support is given in the deal room. It does not include new features or an uptime commitment.`
  }
  return `Non-compete and post-sale support

This contract is part of the sale of ${name} on Product Exit. The handover terms below were set by the seller and are frozen when the offer is accepted. It is binding once the buyer and the seller have each signed by typing their name.

Non-compete
${nonCompete}

Post-sale support
${support}

The buyer accepts these terms as a condition of the purchase. Escrow is not funded until both parties have signed this contract and the other sale agreements.`
}

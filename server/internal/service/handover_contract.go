package service

import (
	"fmt"
	"strings"
)

// HandoverContract is the non-compete and post-sale support agreement.
// The wording is frozen onto the deal when it opens, from the listing's terms.
func HandoverContract(product string, supportDays, nonCompeteMonths int) string {
	product = strings.TrimSpace(product)
	if product == "" {
		product = "this product"
	}
	nonCompete := fmt.Sprintf("The seller is not restricted from competing with %s.", product)
	switch {
	case nonCompeteMonths == 1:
		nonCompete = fmt.Sprintf("For 1 month after the sale is completed, the seller will not create, operate, or acquire a product that competes with %s, and will not help someone else do so.", product)
	case nonCompeteMonths > 1:
		nonCompete = fmt.Sprintf("For %d months after the sale is completed, the seller will not create, operate, or acquire a product that competes with %s, and will not help someone else do so.", nonCompeteMonths, product)
	}
	support := fmt.Sprintf("The seller does not owe support after the handover of %s.", product)
	switch {
	case supportDays == 1:
		support = fmt.Sprintf("For 1 day after the buyer confirms the handover, the seller will answer the buyer's reasonable questions about operating %s. Support is given in the deal room. It does not include new features or an uptime commitment.", product)
	case supportDays > 1:
		support = fmt.Sprintf("For %d days after the buyer confirms the handover, the seller will answer the buyer's reasonable questions about operating %s. Support is given in the deal room. It does not include new features or an uptime commitment.", supportDays, product)
	}
	return fmt.Sprintf(`Non-compete and post-sale support

This contract is part of the sale of %s on Product Exit. The handover terms below were set by the seller and are frozen when the offer is accepted. It is binding once the buyer and the seller have each signed by typing their name.

Non-compete
%s

Post-sale support
%s

The buyer accepts these terms as a condition of the purchase. Escrow is not funded until both parties have signed this contract and the other sale agreements.`, product, nonCompete, support)
}

// signatureName is the typed name recorded as a digital signature.
func signatureName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if err := checkLen("Your name", name, 2, 120); err != nil {
		return "", err
	}
	return name, nil
}

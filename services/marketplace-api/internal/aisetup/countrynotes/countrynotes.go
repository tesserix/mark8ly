// Package countrynotes holds short consumer-law points per country, given to the
// AI as background when it drafts a store's policy pages. They are prompts, not
// legal advice: the store owner reviews every page (or has a lawyer check it).
package countrynotes

import "strings"

var eu = []string{
	"EU consumer law: for most goods bought online, customers can withdraw within 14 days of delivery without giving a reason, and must be refunded within 14 days of withdrawing.",
	"Goods must match their description; the legal guarantee for faulty goods lasts at least 2 years in the EU.",
	"Tell customers who pays return postage; if the policy is silent, the seller pays.",
}

var notes = map[string][]string{
	"AU": {
		"Australian Consumer Law: consumer guarantees apply to goods sold in Australia. For a major problem the customer can choose a refund or replacement; for a minor problem the seller can choose to repair, replace or refund.",
		"A store must not say it gives no refunds; change-of-mind returns are optional and can have conditions.",
	},
	"NZ": {
		"Consumer Guarantees Act: goods must be of acceptable quality, fit for purpose and match their description; a business selling to consumers cannot contract out of it.",
		"Change-of-mind returns are optional; if offered, state the conditions.",
	},
	"GB": {
		"Consumer Contracts Regulations: for most goods bought online, customers can cancel within 14 days of delivery and must be refunded within 14 days of returning the goods.",
		"Consumer Rights Act: customers have 30 days to reject faulty goods for a full refund.",
		"Some items are exempt from cancellation, such as personalised or perishable goods and unsealed hygiene items.",
	},
	"US": {
		"There is no federal right to return goods for a change of mind; the store's own policy governs, and some states (for example California and New York) require the policy to be shown clearly.",
		"FTC Mail Order Rule: ship within the time stated (or 30 days if none is stated), or tell the customer and offer to cancel with a refund.",
	},
	"CA": {
		"Consumer protection is set by each province; there is no general right to return goods for a change of mind, so state the policy clearly.",
		"Online sales rules in several provinces require clear disclosure of the price, delivery and cancellation terms.",
	},
	"IN": {
		"Consumer Protection (E-Commerce) Rules 2020: show return, refund, exchange, warranty, delivery and shipment terms, and the grievance officer's name and contact details.",
		"Process refunds within a reasonable time and do not charge cancellation fees unless the customer is told up front.",
	},
	"IE": eu,
}

// EU member states share the EU points.
var euCountries = "AT BE BG HR CY CZ DK EE FI FR DE GR HU IT LV LT LU MT NL PL PT RO SK SI ES SE"

var general = []string{
	"Follow your local consumer law: describe when customers can return or cancel, how refunds are paid, who pays return postage, and how to contact the store.",
}

// For returns the notes for a country code (ISO 3166-1 alpha-2; UK is accepted for GB).
func For(country string) []string {
	c := strings.ToUpper(strings.TrimSpace(country))
	if c == "UK" {
		c = "GB"
	}
	if n, ok := notes[c]; ok {
		return n
	}
	if len(c) == 2 && strings.Contains(euCountries, c) {
		return eu
	}
	return general
}

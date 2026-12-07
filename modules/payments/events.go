package payments

// Paid is emitted after a pending payment becomes paid (idempotent: once).
type Paid struct {
	Payment Payment
}

// Failed is emitted after a pending payment is marked failed.
type Failed struct {
	Payment Payment
}

package entities

// Product represents a joined row from ospos_items + ospos_item_quantities.
type Product struct {
	ItemID      int     `db:"item_id"`
	Name        string  `db:"name"`
	Category    string  `db:"category"`
	Description string  `db:"description"`
	CostPrice   float64 `db:"cost_price"`
	UnitPrice   float64 `db:"unit_price"`
	Quantity    float64 `db:"quantity"`
}

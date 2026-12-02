package product

import (
	"context"
	"fmt"

	"golang-rest-api/internal/entities"
	"golang-rest-api/internal/infrastructure/mariadb"
)

const queryFetchActiveProducts = `
SELECT
    i.item_id,
    i.name,
    COALESCE(i.category, '') AS category,
    COALESCE(i.description, '') AS description,
    i.cost_price,
    i.unit_price,
    COALESCE(q.quantity, 0) AS quantity
FROM ospos_items i
LEFT JOIN (
    SELECT item_id, SUM(quantity) AS quantity
    FROM ospos_item_quantities
    GROUP BY item_id
) q ON i.item_id = q.item_id
WHERE i.deleted = 0
ORDER BY i.item_id
`

// Repository reads product data from the OSPOS MariaDB.
type Repository struct {
	db mariadb.IMariaDB
}

// NewRepository creates a MariaDB product repository backed by the MariaDB interface.
func NewRepository(db mariadb.IMariaDB) *Repository {
	return &Repository{db: db}
}

// FetchProducts retrieves all non-deleted products with their aggregated stock quantities.
func (r *Repository) FetchProducts(ctx context.Context) ([]entities.Product, error) {
	rows, err := r.db.QueryContext(ctx, queryFetchActiveProducts)
	if err != nil {
		return nil, fmt.Errorf("mariadb product: query failed: %w", err)
	}
	defer rows.Close()

	var products []entities.Product
	for rows.Next() {
		var p entities.Product
		if err := rows.Scan(
			&p.ItemID,
			&p.Name,
			&p.Category,
			&p.Description,
			&p.CostPrice,
			&p.UnitPrice,
			&p.Quantity,
		); err != nil {
			return nil, fmt.Errorf("mariadb product: scan failed: %w", err)
		}
		products = append(products, p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mariadb product: rows iteration error: %w", err)
	}

	return products, nil
}

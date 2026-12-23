// Package sample holds the built in shop dataset used by the demo and
// the evaluation gates. Every value is synthetic.
package sample

import (
	"fmt"

	"github.com/mekala27-45/schemaglossary/internal/model"
)

var firstNames = []string{"Maya", "Liam", "Sofia", "Noah", "Ava", "Ethan", "Mia", "Lucas", "Amara", "Owen", "Priya", "Felix"}
var lastNames = []string{"Sharma", "Osei", "Novak", "Garcia", "Kim", "Haddad", "Berg", "Costa", "Rao", "Fischer", "Ali", "Moreau"}
var cities = []string{"Austin", "Denver", "Chicago", "Seattle", "Miami", "Boston"}
var countries = []string{"US", "US", "US", "CA", "GB", "DE"}
var statuses = []string{"paid", "paid", "shipped", "shipped", "delivered", "refunded"}
var channels = []string{"web", "web", "mobile", "store"}

// Tables returns customers, products, and orders with planted key
// relationships, personal data columns, and money and status columns.
func Tables() []model.Table {
	customers := model.Table{Name: "customers", Columns: []string{
		"customer_id", "full_name", "email", "phone", "city", "country",
		"is_active", "created_at",
	}}
	for i := 0; i < 24; i++ {
		first := firstNames[i%len(firstNames)]
		last := lastNames[(i*5)%len(lastNames)]
		customers.Rows = append(customers.Rows, []string{
			fmt.Sprintf("%d", 1001+i),
			first + " " + last,
			fmt.Sprintf("%s.%s%d@example.com", lower(first), lower(last), i),
			fmt.Sprintf("+1 555 010 %04d", 1000+i*7),
			cities[i%len(cities)],
			countries[i%len(countries)],
			fmt.Sprintf("%v", i%5 != 4),
			fmt.Sprintf("2026-%02d-%02d 09:15:00", 1+i%9, 1+i%27),
		})
	}
	products := model.Table{Name: "products", Columns: []string{
		"product_id", "sku", "product_name", "category", "unit_price", "stock_count",
	}}
	categories := []string{"audio", "home", "fitness", "office"}
	for i := 0; i < 8; i++ {
		products.Rows = append(products.Rows, []string{
			fmt.Sprintf("%d", 501+i),
			fmt.Sprintf("SKU-%04d", 7000+i*13),
			fmt.Sprintf("Item %c", 'A'+i),
			categories[i%len(categories)],
			fmt.Sprintf("%.2f", 19.99+float64(i)*7.5),
			fmt.Sprintf("%d", 40-i*3),
		})
	}
	orders := model.Table{Name: "orders", Columns: []string{
		"order_id", "customer_id", "product_id", "status", "channel",
		"quantity", "total_amount", "currency", "ordered_at", "shipped_at",
	}}
	for i := 0; i < 36; i++ {
		shipped := ""
		if i%4 != 3 {
			shipped = fmt.Sprintf("2026-10-%02d 14:30:00", 1+i%27)
		}
		orders.Rows = append(orders.Rows, []string{
			fmt.Sprintf("%d", 90001+i),
			fmt.Sprintf("%d", 1001+(i*7)%24),
			fmt.Sprintf("%d", 501+(i*3)%8),
			statuses[i%len(statuses)],
			channels[i%len(channels)],
			fmt.Sprintf("%d", 1+i%4),
			fmt.Sprintf("%.2f", 24.50+float64(i%9)*11.25),
			"USD",
			fmt.Sprintf("2026-10-%02d 11:05:00", 1+i%27),
			shipped,
		})
	}
	return []model.Table{customers, products, orders}
}

// DriftedTables returns the same shop after a schema edit: orders gains
// a personal data column and a gift flag, loses channel, quantity turns
// decimal, and shipped_at goes mostly null.
func DriftedTables() []model.Table {
	tables := Tables()
	orders := tables[2]
	drifted := model.Table{Name: "orders", Columns: []string{
		"order_id", "customer_id", "product_id", "status",
		"quantity", "total_amount", "currency", "ordered_at", "shipped_at",
		"customer_email", "is_gift",
	}}
	for i, row := range orders.Rows {
		shipped := row[9]
		if i%5 != 0 {
			shipped = ""
		}
		drifted.Rows = append(drifted.Rows, []string{
			row[0], row[1], row[2], row[3],
			row[5] + ".0", row[6], row[7], row[8], shipped,
			fmt.Sprintf("buyer%d@example.com", i),
			fmt.Sprintf("%v", i%6 == 0),
		})
	}
	tables[2] = drifted
	return tables
}

func lower(value string) string {
	out := []byte(value)
	for i, b := range out {
		if b >= 'A' && b <= 'Z' {
			out[i] = b + 32
		}
	}
	return string(out)
}

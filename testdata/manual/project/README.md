# Moonpost shipping

A tiny Go package for manual OpenLune checks. Prices use integer cents.
Shipping costs 500 cents for subtotals below 5,000 cents and is free at or above
5,000 cents. Callers supply nonnegative subtotals.

Run `go test ./...` to check the free-shipping boundary. There are no external
dependencies or network services.

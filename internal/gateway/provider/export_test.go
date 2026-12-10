package provider

import "time"

// SetCatalogClockForTest sets the clock before the catalog starts serving requests.
func SetCatalogClockForTest(c *Catalog, now func() time.Time) { c.now = now }

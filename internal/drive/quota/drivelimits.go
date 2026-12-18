package quota

import "time"

const (
	MaxChildren = 500_000

	DailyUpload = 750_000_000_000

	MaxFileSize = 5_497_558_138_880
)

const QuotaWindow = 24 * time.Hour

const (
	FreeUnitsPerDay = 400_000_000

	FreeBytesPerDay = 1_000_000_000_000
)

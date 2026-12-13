package httpx

const (
	maxResponseBytes = 1 << 20
	maxDrainBytes    = 64 << 10
	maxErrorBytes    = 4 << 10
)

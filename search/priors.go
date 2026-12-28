package search

import . "hobot-go/params"

func captureBonus(size int) float64 {
	if size == 1 {
		return PriorCapture
	}
	return PriorCaptureMany
}


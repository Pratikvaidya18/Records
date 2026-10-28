package platform

import (
	"testing"
	"time"
)

func TestTwentyThousandRowsStayInSmallBatches(t *testing.T) {
	const n = 20_000
	start := time.Now()
	var seen, max int
	batches, err := writeScale(n, registerBatchSize, func(start, end int) error {
		if got := end - start; got > max {
			max = got
		}
		seen += end - start
		return nil
	})
	elapsed := time.Since(start)
	if err != nil || seen != n || batches != 20 || max != registerBatchSize {
		t.Fatalf("seen %d batches %d max %d err %v", seen, batches, max, err)
	}
	if elapsed > time.Second {
		t.Fatalf("planning 20,000 rows took %s", elapsed)
	}
}

func TestTwoMillionDoesNotBecomeOneSlice(t *testing.T) {
	const n = 2_000_000
	start := time.Now()
	var seen, max int
	batches, err := writeScale(n, registerBatchSize, func(start, end int) error {
		if got := end - start; got > max {
			max = got
		}
		seen += end - start
		return nil
	})
	elapsed := time.Since(start)
	if err != nil || seen != n || batches != 2000 || max != registerBatchSize {
		t.Fatalf("seen %d batches %d max %d err %v", seen, batches, max, err)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("walking 20 lakh slots took %s", elapsed)
	}
}

func TestRegisterRunRejectsPastTheCeiling(t *testing.T) {
	if _, err := writeScale(registerRunMax+1, registerBatchSize, func(int, int) error { return nil }); err == nil {
		t.Fatal("accepted more than 20 lakh")
	}
}

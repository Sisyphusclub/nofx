package coinank

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if TestApikey == "" {
		fmt.Println("Skipping Coinank integration tests; set COINANK_API_KEY to run them.")
		os.Exit(0)
	}

	os.Exit(m.Run())
}

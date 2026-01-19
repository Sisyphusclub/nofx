package llm

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("QWEN_APP_ID") == "" || os.Getenv("QWEN_API_KEY") == "" {
		fmt.Println("Skipping Qwen integration tests; set QWEN_APP_ID and QWEN_API_KEY to run them.")
		os.Exit(0)
	}

	os.Exit(m.Run())
}

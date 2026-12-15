package shelltest_test

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(runPackageTests(m))
}

//go:build !race

package shelltest_test

import "testing"

func runPackageTests(m *testing.M) int { return m.Run() }

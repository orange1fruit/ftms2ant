package buildinfo

import "testing"

func TestSummaryUsesDefaultBuildMetadata(t *testing.T) {
	got := Summary()
	want := "ftms2ant dev (commit unknown, built unknown)"
	if got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
}

package main

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	var stdout bytes.Buffer
	logger := log.New(bytes.NewBuffer(nil), "", 0)

	if err := run(logger, &stdout, bytes.NewBuffer(nil), []string{"version"}); err != nil {
		t.Fatalf("run(version): %v", err)
	}

	if got := stdout.String(); !strings.Contains(got, "ftms2ant dev") {
		t.Fatalf("version output = %q, want ftms2ant dev", got)
	}
}

func TestUsageTextMentionsVersionAndReplayFixture(t *testing.T) {
	text := usageText()

	for _, want := range []string{
		"ftms2ant version",
		"testdata/ftms-replay.log",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("usageText() missing %q in %q", want, text)
		}
	}
}

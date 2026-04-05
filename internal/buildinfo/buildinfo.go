package buildinfo

import "fmt"

const Name = "ftms2ant"

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func Version() string {
	return version
}

func Commit() string {
	return commit
}

func BuildDate() string {
	return date
}

func Summary() string {
	return fmt.Sprintf("%s %s (commit %s, built %s)", Name, version, commit, date)
}

package version

import "fmt"

var (
	buildVersion string
	buildDate    string
	buildCommit  string
)

func PrintVersionInfo() {
	fmt.Printf("Build version: %s\n", valueOrNA(buildVersion))
	fmt.Printf("Build date: %s\n", valueOrNA(buildDate))
	fmt.Printf("Build commit: %s\n", valueOrNA(buildCommit))
}

func valueOrNA(value string) string {
	if value == "" {
		return "N/A"
	}

	return value
}

//go:build ignore

package changelog

import "fmt"

func main() {
	entries := Load()
	fmt.Printf("All entries: %d\n", len(entries))
	for _, e := range entries {
		fmt.Printf("  %s\n", e.Version)
	}
	fmt.Println("\nNewer than v0.1.0:")
	for _, e := range NewerThan(entries, "v0.1.0") {
		fmt.Printf("  %s: %d changes\n", e.Version, len(e.Changes))
	}
	fmt.Printf("Newer than v0.2.0: %d\n", len(NewerThan(entries, "v0.2.0")))
	fmt.Printf("Newer than '': %d\n", len(NewerThan(entries, "")))
}

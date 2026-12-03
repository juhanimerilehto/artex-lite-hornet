package main

import (
	"fmt"
	"os"

	"github.com/juhanimerilehto/artex-lite-hornet/internal/version"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Printf("artex-lite-hornet %s (frozen-set scope model)\n", version.Version)
		os.Exit(0)
	}

	fmt.Println("ARTEX Lite Hornet - Agentic Cyber Red-Teaming Framework")
	fmt.Println("Frozen-set scope model: validate-once-then-fast-membership-check")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  artex-lite-hornet version    Show version")
	fmt.Println()
	fmt.Println("Note: Full command implementation pending - this is the foundational build")
	fmt.Println("      with the core frozen-set scope model in internal/scope/")
}

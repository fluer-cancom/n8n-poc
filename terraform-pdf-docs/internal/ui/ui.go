package ui

import (
	"fmt"

	"github.com/fatih/color"
)

var (
	cyan    = color.New(color.FgCyan, color.Bold)
	green   = color.New(color.FgGreen)
	yellow  = color.New(color.FgYellow)
	red     = color.New(color.FgRed, color.Bold)
	bold    = color.New(color.Bold)
	dimmed  = color.New(color.Faint)
)

func PrintBanner() {
	cyan.Println("┌─────────────────────────────────────────────┐")
	cyan.Println("│       Terraform PDF Documentation CLI       │")
	cyan.Println("│         Azure Infrastructure Docs           │")
	cyan.Println("└─────────────────────────────────────────────┘")
	fmt.Println()
}

func PrintStep(current, total int, msg string) {
	bold.Printf("[%d/%d] ", current, total)
	fmt.Println(msg)
}

func PrintInfo(format string, args ...interface{}) {
	dimmed.Printf("  → ")
	fmt.Printf(format+"\n", args...)
}

func PrintSuccess(format string, args ...interface{}) {
	green.Printf("  ✓ ")
	fmt.Printf(format+"\n", args...)
}

func PrintWarning(format string, args ...interface{}) {
	yellow.Printf("  ⚠ ")
	fmt.Printf(format+"\n", args...)
}

func PrintError(format string, args ...interface{}) {
	red.Printf("  ✗ ")
	fmt.Printf(format+"\n", args...)
}

func PrintDone(outputPath string) {
	green.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	green.Printf("  Done! PDF saved to: %s\n", outputPath)
	green.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
}

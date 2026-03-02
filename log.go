package main

import (
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/lipgloss"
)

// Tree connector characters.
const (
	connBranch = "├─ "
	connLast   = "└─ "
	connPipe   = "│  "
	connBlank  = "   "
	connCheck  = " ✓"
	connCross  = " ✗"
	connWarn   = " ⚠"
)

// Styles for tree output.
var (
	rootStyle    = lipgloss.NewStyle().Bold(true)
	sectionStyle = lipgloss.NewStyle().Bold(true)
	stepStyle    = lipgloss.NewStyle()
	successMark  = lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Render(connCheck)
	failMark     = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Render(connCross)
	warnMark     = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render(connWarn)
	dimStyle     = lipgloss.NewStyle().Faint(true)
	urlStyle     = lipgloss.NewStyle().Faint(true)
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

// TreeLogger renders a progressive tree-structured output to an io.Writer.
//
// The tree structure is determined by a stack of "last child" flags. Each level
// in the stack indicates whether the current node at that depth is the last
// child of its parent. This lets us compute the correct prefix (│ vs blank)
// for continuation lines.
type TreeLogger struct {
	w     io.Writer
	stack []bool // stack of isLast flags per depth level
}

// NewTreeLogger creates a TreeLogger that writes to w.
func NewTreeLogger(w io.Writer) *TreeLogger {
	return &TreeLogger{w: w}
}

// prefix computes the tree prefix string for the current depth, using the
// stack of isLast flags. The last element in the stack determines the
// connector (├─ vs └─), while earlier elements determine continuation
// (│  vs    ).
func (t *TreeLogger) prefix(isLast bool) string {
	var s string
	for _, last := range t.stack {
		if last {
			s += connBlank
		} else {
			s += connPipe
		}
	}
	if isLast {
		s += connLast
	} else {
		s += connBranch
	}
	return dimStyle.Render(s)
}

// Root prints the root node of the tree (the version string).
func (t *TreeLogger) Root(text string) {
	fmt.Fprintln(t.w, rootStyle.Render(text))
}

// BeginSection prints a section header and pushes onto the stack.
// isLast should be true if this is the last top-level section.
func (t *TreeLogger) BeginSection(text string, isLast bool) {
	fmt.Fprintf(t.w, "%s%s\n", t.prefix(isLast), sectionStyle.Render(text))
	t.stack = append(t.stack, isLast)
}

// EndSection pops the current section from the stack.
func (t *TreeLogger) EndSection() {
	if len(t.stack) > 0 {
		t.stack = t.stack[:len(t.stack)-1]
	}
}

// Step prints a leaf node with a success mark.
func (t *TreeLogger) Step(text string, isLast bool) {
	fmt.Fprintf(t.w, "%s%s%s\n", t.prefix(isLast), stepStyle.Render(text), successMark)
}

// StepWarn prints a leaf node with a warning mark.
func (t *TreeLogger) StepWarn(text string, isLast bool) {
	fmt.Fprintf(t.w, "%s%s%s\n", t.prefix(isLast), stepStyle.Render(text), warnMark)
}

// StepFail prints a leaf node with a failure mark.
func (t *TreeLogger) StepFail(text string, isLast bool) {
	fmt.Fprintf(t.w, "%s%s%s\n", t.prefix(isLast), stepStyle.Render(text), failMark)
}

// StepText prints a leaf node with no status mark (e.g. a URL).
func (t *TreeLogger) StepText(text string, isLast bool) {
	fmt.Fprintf(t.w, "%s%s\n", t.prefix(isLast), urlStyle.Render(text))
}

// BeginStep prints a step that has children and pushes onto the stack.
// Use this for sub-sections like individual build platforms.
func (t *TreeLogger) BeginStep(text string, isLast bool) {
	fmt.Fprintf(t.w, "%s%s%s\n", t.prefix(isLast), stepStyle.Render(text), successMark)
	t.stack = append(t.stack, isLast)
}

// EndStep pops the sub-section from the stack.
func (t *TreeLogger) EndStep() {
	if len(t.stack) > 0 {
		t.stack = t.stack[:len(t.stack)-1]
	}
}

// die prints a fatal error and exits.
func die(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%s %s\n",
		errorStyle.Render("error:"),
		fmt.Sprintf(format, args...))
	os.Exit(1)
}

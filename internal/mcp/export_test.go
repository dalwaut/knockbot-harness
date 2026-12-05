package mcp

// ViewRoutineForTest exposes the mirror type to this directory's external test
// package, which can import internal/server while this package cannot: server
// imports mcp, and the import may not go back the other way.
type ViewRoutineForTest = viewRoutine

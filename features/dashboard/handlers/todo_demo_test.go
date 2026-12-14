// Dashboard fixtures that ride the todo demo slice.
package handlers

import (
	"os"
	"path/filepath"
	"testing"
)

// requireTodoDemo skips in a tree scaffolded without demos: the fixture inserts
// rows into the todo slice's own table (ext_todo_todos) and registers its
// metric provider, so without the slice there is nothing to render.
func requireTodoDemo(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join("..", "..", "todo")); err != nil {
		t.Skip("no todo demo slice in this checkout: the fixture rides its table")
	}
}

package files

import (
	"path/filepath"
	"testing"

	"gamelauncher/internal/testutil"
)

func TestDirSize(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(dir, "a.bin"), "", 3*testutil.MB)
	testutil.WriteFile(t, filepath.Join(dir, "sous", "b.bin"), "", testutil.MB)
	if got := DirSize(dir); got != 4*testutil.MB {
		t.Fatalf("%d", got)
	}
}

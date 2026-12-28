package servers

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContainerMemoryUsesTheContainersOwnLimit(t *testing.T) {
	for name, tc := range map[string]struct {
		files       map[string]string
		used, total int64
	}{
		"no cgroup":  {nil, 50, 1000},
		"no limit":   {map[string]string{"memory.max": "max\n"}, 50, 1000},
		"with limit": {map[string]string{"memory.max": "400\n", "memory.current": "300\n", "memory.stat": "anon 100\ninactive_file 120\n"}, 180, 400},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, content := range tc.files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if used, total := containerMemory(dir, 50, 1000); used != tc.used || total != tc.total {
				t.Fatalf("got %d of %d, want %d of %d", used, total, tc.used, tc.total)
			}
		})
	}
}

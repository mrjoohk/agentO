package validate

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Validations of one run that run at the same time make their directories in
// the run's directory and remove it once it is empty: one's removal must not
// fall between the other's making of the run's directory and of its own in
// it (CL-135).
func TestRunDirIsNotRemovedUnderAValidationMakingItsOwn(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "tmp", "r1")
	const goroutines, each = 4, 1500
	errs := make(chan error, goroutines)
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				dir := filepath.Join(parent, fmt.Sprintf("v%d-%d", g, i))
				if err := makeInRunDir(dir); err != nil {
					errs <- fmt.Errorf("try %d: %w", i, err)
					return
				}
				removeWithEmptyParent(dir)
			}
		}(g)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if _, err := os.Stat(parent); !os.IsNotExist(err) {
		t.Errorf("the run's directory is still there: %v", err)
	}
}

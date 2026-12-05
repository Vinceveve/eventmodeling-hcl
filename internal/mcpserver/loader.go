package mcpserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/app"
	"github.com/event-modeling-hcl/eventmodeling-hcl/internal/query"
)

// loader keeps the last built query of one model path. Each call to load
// compares a fingerprint of the files on disk with the fingerprint of the
// last build, and parses the model again only when they differ.
type loader struct {
	path    string
	profile app.Profile

	mu          sync.Mutex
	fingerprint string
	query       *query.Query
	err         error
	builds      int
}

func newLoader(path string, profile app.Profile) *loader {
	return &loader{path: path, profile: profile}
}

// load returns the query of the current model. A model with a core error has
// no query: the error lists every error diagnostic, one per line, each with
// its file:line:column.
func (l *loader) load() (*query.Query, error) {
	fingerprint := fingerprintOf(l.path)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.builds > 0 && fingerprint == l.fingerprint {
		return l.query, l.err
	}
	l.fingerprint = fingerprint
	l.builds++
	l.query, l.err = build(l.path, l.profile)
	return l.query, l.err
}

func build(path string, profile app.Profile) (*query.Query, error) {
	files, diagnostics := app.ReadModel(path)
	if files == nil {
		return nil, diagnosticsError(path, diagnostics)
	}
	built, diagnostics := app.ValidatedModelFiles(path, files, profile)
	if built == nil {
		return nil, diagnosticsError(path, diagnostics)
	}
	return query.New(built, len(diagnostics)), nil
}

func diagnosticsError(path string, diagnostics app.Diagnostics) error {
	var lines []string
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == "Error" {
			lines = append(lines, diagnostic.String())
		}
	}
	if len(lines) == 0 {
		return fmt.Errorf("model %s could not be loaded", path)
	}
	return errors.New("model " + path + " has errors:\n" + strings.Join(lines, "\n"))
}

// fingerprintOf summarizes the modification time and size of path and, for a
// folder, of the folder itself and every *.em.hcl entry in it. Adding,
// removing, renaming, or editing a member file changes it. The fingerprint
// may also change for a file that is not a member; that only costs a reload.
func fingerprintOf(path string) string {
	var builder strings.Builder
	stamp := func(name string) {
		info, err := os.Stat(name)
		if err != nil {
			fmt.Fprintf(&builder, "%s:missing;", name)
			return
		}
		fmt.Fprintf(&builder, "%s:%d:%d;", name, info.ModTime().UnixNano(), info.Size())
	}
	stamp(path)
	entries, err := os.ReadDir(path)
	if err != nil {
		return builder.String()
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".em.hcl") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		stamp(filepath.Join(path, name))
	}
	return builder.String()
}

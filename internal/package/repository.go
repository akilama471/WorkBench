package pkg

import (
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Repository holds the package manifests known to this process. It is safe for
// concurrent use.
type Repository struct {
	mu        sync.RWMutex
	manifests map[string]*Manifest
}

func NewRepository() *Repository {
	return &Repository{
		manifests: make(map[string]*Manifest),
	}
}

// Register adds a manifest, normalizing its platform/architecture/ID first.
// Registering the same key twice replaces the previous entry.
func (r *Repository) Register(m *Manifest) {
	if m == nil {
		return
	}
	m.Normalize()
	key := repoKey(m.ID, m.Version, m.Platform, m.Architecture)
	r.mu.Lock()
	r.manifests[key] = m
	r.mu.Unlock()
}

// Load parses a catalog document and replaces the repository contents. On
// error the previous contents are kept.
func (r *Repository) Load(data []byte) error {
	manifests, err := ParseCatalog(data)
	if err != nil {
		return err
	}
	r.Replace(manifests)
	return nil
}

// Replace swaps the repository contents with manifests.
func (r *Repository) Replace(manifests []*Manifest) {
	next := make(map[string]*Manifest, len(manifests))
	for _, m := range manifests {
		if m == nil {
			continue
		}
		m.Normalize()
		next[repoKey(m.ID, m.Version, m.Platform, m.Architecture)] = m
	}
	r.mu.Lock()
	r.manifests = next
	r.mu.Unlock()
}

func (r *Repository) Find(id, version, platform, architecture string) (*Manifest, bool) {
	key := repoKey(id, version, platform, architecture)
	r.mu.RLock()
	m, exists := r.manifests[key]
	r.mu.RUnlock()
	return m, exists
}

// FindCurrent looks up a build for the running platform and architecture.
func (r *Repository) FindCurrent(id, version string) (*Manifest, bool) {
	return r.Find(id, version, runtime.GOOS, runtime.GOARCH)
}

// FindByPlatform is kept for callers that perform their own normalization.
func (r *Repository) FindByPlatform(id, version, platform, architecture string) (*Manifest, bool) {
	return r.Find(id, version, platform, architecture)
}

// All returns every known manifest ordered by ID, then newest version first.
func (r *Repository) All() []*Manifest {
	r.mu.RLock()
	result := make([]*Manifest, 0, len(r.manifests))
	for _, m := range r.manifests {
		result = append(result, m)
	}
	r.mu.RUnlock()

	sortManifests(result)
	return result
}

// ForPlatform returns manifests matching platform/architecture, ordered by ID
// and newest version first.
func (r *Repository) ForPlatform(platform, architecture string) []*Manifest {
	platform = NormalizePlatform(platform)
	architecture = NormalizeArch(architecture)

	r.mu.RLock()
	result := make([]*Manifest, 0, len(r.manifests))
	for _, m := range r.manifests {
		if m.Platform == platform && m.Architecture == architecture {
			result = append(result, m)
		}
	}
	r.mu.RUnlock()

	sortManifests(result)
	return result
}

// ForCurrentPlatform returns manifests matching the running platform/arch.
func (r *Repository) ForCurrentPlatform() []*Manifest {
	return r.ForPlatform(runtime.GOOS, runtime.GOARCH)
}

// Versions lists installed-catalog versions of id for the running platform,
// newest first.
func (r *Repository) Versions(id string) []string {
	manifests := r.ForCurrentPlatform()
	versions := make([]string, 0, len(manifests))
	seen := make(map[string]bool)
	for _, m := range manifests {
		if m.ID == id && !seen[m.Version] {
			seen[m.Version] = true
			versions = append(versions, m.Version)
		}
	}
	return versions
}

// Len reports the number of known manifests.
func (r *Repository) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.manifests)
}

func repoKey(id, version, platform, architecture string) string {
	return strings.ToLower(strings.TrimSpace(id)) + ":" +
		strings.TrimSpace(version) + ":" +
		NormalizePlatform(platform) + ":" +
		NormalizeArch(architecture)
}

func sortManifests(manifests []*Manifest) {
	sort.SliceStable(manifests, func(i, j int) bool {
		a, b := manifests[i], manifests[j]
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if cmp := compareVersionStrings(a.Version, b.Version); cmp != 0 {
			return cmp > 0
		}
		if a.Platform != b.Platform {
			return a.Platform < b.Platform
		}
		return a.Architecture < b.Architecture
	})
}

// compareVersionStrings compares dotted numeric versions numerically so that
// 8.4.10 sorts above 8.4.9.
func compareVersionStrings(a, b string) int {
	pa := strings.FieldsFunc(a, func(r rune) bool { return r == '.' || r == '-' || r == '_' || r == '+' })
	pb := strings.FieldsFunc(b, func(r rune) bool { return r == '.' || r == '-' || r == '_' || r == '+' })
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var va, vb int
		var ta, tb string
		if i < len(pa) {
			num, used := leadingNumber(pa[i])
			va, ta = num, pa[i][used:]
		}
		if i < len(pb) {
			num, used := leadingNumber(pb[i])
			vb, tb = num, pb[i][used:]
		}
		if va != vb {
			if va < vb {
				return -1
			}
			return 1
		}
		if ta != tb {
			return strings.Compare(ta, tb)
		}
	}
	return strings.Compare(a, b)
}

func leadingNumber(s string) (int, int) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, 0
	}
	n, _ := strconv.Atoi(s[:i])
	return n, i
}

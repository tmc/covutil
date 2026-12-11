package covutil

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tmc/covutil/coverage"
	icoverage "github.com/tmc/covutil/internal/coverage"
	icmerge "github.com/tmc/covutil/internal/coverage/cmerge"
	idecodecounter "github.com/tmc/covutil/internal/coverage/decodecounter"
)

// BatchLoaderStats reports cumulative loading statistics for a BatchLoader.
type BatchLoaderStats struct {
	MetaDecodes   int
	MetaCacheHits int
	CounterFiles  int
}

type cachedMeta struct {
	meta         MetaFile
	functionKeys [][]PkgFuncKey
	wantCounters [][]int
}

// BatchLoader loads coverage profiles from directories while caching decoded
// MetaFiles by their 16-byte FileHash. When loading many per-seed directories
// produced by the same instrumented binary, metadata is decoded once and
// subsequent directories stream only covcounters.* files.
//
// A BatchLoader is safe for concurrent use.
type BatchLoader struct {
	mu    sync.RWMutex
	cache map[[16]byte]*cachedMeta

	metaDecodes   atomic.Int64
	metaCacheHits atomic.Int64
	counterFiles  atomic.Int64
}

// NewBatchLoader returns a new BatchLoader with an empty metadata cache.
func NewBatchLoader() *BatchLoader {
	return &BatchLoader{
		cache: make(map[[16]byte]*cachedMeta),
	}
}

// Stats returns cumulative decode, cache-hit, and counter-file counts.
func (l *BatchLoader) Stats() BatchLoaderStats {
	return BatchLoaderStats{
		MetaDecodes:   int(l.metaDecodes.Load()),
		MetaCacheHits: int(l.metaCacheHits.Load()),
		CounterFiles:  int(l.counterFiles.Load()),
	}
}

// LoadPodDir loads a single coverage pod directory from the local filesystem.
func (l *BatchLoader) LoadPodDir(dir string) (*Profile, error) {
	return l.LoadDir(os.DirFS(dir), ".")
}

// LoadDir loads a single coverage pod from dir within fsys.
//
// If dir contains a covmeta.<hash> file whose 16-byte hash is already cached,
// metadata decoding is skipped and only covcounters.* files are streamed.
// If dir contains no covmeta.* file, LoadDir looks up the metadata in its
// cache using the MetaHash from the first counter file header.
//
// LoadDir fails closed on any metadata hash mismatch, corrupt counter file,
// out-of-range package or function index, or counter length mismatch.
func (l *BatchLoader) LoadDir(fsys fs.FS, dir string) (*Profile, error) {
	if fsys == nil {
		return nil, fmt.Errorf("load coverage dir: nil filesystem")
	}
	if dir == "" {
		dir = "."
	}

	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("reading coverage dir %s: %w", dir, err)
	}

	var metaName string
	var metaHash [16]byte
	var hasMetaHash bool
	var counterNames []string

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if tag, ok := parseMetaFileName(name); ok {
			if metaName != "" {
				return nil, fmt.Errorf("multiple metadata files in %s: %s and %s", dir, metaName, name)
			}
			metaName = name
			if h, ok := parseHexHash(tag); ok {
				metaHash = h
				hasMetaHash = true
			}
			continue
		}
		if isCounterFileName(name) {
			counterNames = append(counterNames, name)
		}
	}

	if metaName == "" && len(counterNames) == 0 {
		return nil, fmt.Errorf("no coverage files in %s", dir)
	}

	var cm *cachedMeta
	var metaPath string

	if metaName != "" {
		metaPath = path.Join(dir, metaName)
		if hasMetaHash {
			cm = l.lookupCache(metaHash)
		}
		if cm != nil {
			l.metaCacheHits.Add(1)
		} else {
			cm, err = l.decodeAndCacheMeta(fsys, metaPath, metaHash, hasMetaHash)
			if err != nil {
				return nil, err
			}
		}
	}

	// If no covmeta file was present, resolve metadata via the first counter header.
	var preloadedFirst []byte
	if cm == nil {
		firstPath := path.Join(dir, counterNames[0])
		data, err := fs.ReadFile(fsys, firstPath)
		if err != nil {
			return nil, fmt.Errorf("reading counter file %s: %w", firstPath, err)
		}
		cdr, err := idecodecounter.NewCounterDataReader(firstPath, bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("parsing counter file %s: %w", firstPath, err)
		}
		h := cdr.MetaHash()
		cm = l.lookupCache(h)
		if cm == nil {
			return nil, fmt.Errorf("no metadata file in %s for hash %x", dir, h)
		}
		l.metaCacheHits.Add(1)
		metaPath = cm.meta.FilePath
		preloadedFirst = data
	}

	metaCopy := cm.meta
	metaCopy.FilePath = metaPath
	profile := &Profile{
		Meta: metaCopy,
		Args: make(map[string]string),
	}

	var merger icmerge.Merger
	if err := merger.SetModeAndGranularity("", coverage.InternalCounterMode(cm.meta.Mode), coverage.InternalCounterGranularity(cm.meta.Granularity)); err != nil {
		return nil, fmt.Errorf("setting merge policy for %s: %w", metaPath, err)
	}

	var fp idecodecounter.FuncPayload
	var reader bytes.Reader
	var countSlab []uint32

	for i, name := range counterNames {
		counterPath := path.Join(dir, name)
		var data []byte
		if i == 0 && preloadedFirst != nil {
			data = preloadedFirst
		} else {
			data, err = fs.ReadFile(fsys, counterPath)
			if err != nil {
				return nil, fmt.Errorf("reading counter file %s: %w", counterPath, err)
			}
		}

		reader.Reset(data)
		cdr, err := idecodecounter.NewCounterDataReader(counterPath, &reader)
		if err != nil {
			return nil, fmt.Errorf("parsing counter file %s: %w", counterPath, err)
		}
		if got := cdr.MetaHash(); got != cm.meta.FileHash {
			return nil, fmt.Errorf("counter file %s: metadata hash %x mismatches %x", counterPath, got, cm.meta.FileHash)
		}
		if fnHash, ok := parseCounterFileHash(name); ok && fnHash != cm.meta.FileHash {
			return nil, fmt.Errorf("counter file %s: filename hash %x mismatches %x", counterPath, fnHash, cm.meta.FileHash)
		}

		l.counterFiles.Add(1)

		numSegs := cdr.NumSegments()
		for s := uint32(0); s < numSegs; s++ {
			if s > 0 {
				ok, err := cdr.BeginNextSegment()
				if err != nil {
					return nil, fmt.Errorf("beginning segment %d in %s: %w", s, counterPath, err)
				}
				if !ok {
					return nil, fmt.Errorf("expected segment %d in %s but found no more", s, counterPath)
				}
			}
			if i == 0 && s == 0 {
				profile.Args = cdr.Args()
			}
			if profile.Counters == nil {
				profile.Counters = make(map[PkgFuncKey][]uint32, cdr.NumFunctionsInSegment())
			}

			for {
				ok, err := cdr.NextFunc(&fp)
				if err != nil {
					return nil, fmt.Errorf("reading function in segment %d of %s: %w", s, counterPath, err)
				}
				if !ok {
					break
				}
				if uint64(fp.PkgIdx) >= uint64(len(cm.meta.Packages)) {
					return nil, fmt.Errorf("counter file %s: invalid package index %d", counterPath, fp.PkgIdx)
				}
				pkgKeys := cm.functionKeys[fp.PkgIdx]
				if uint64(fp.FuncIdx) >= uint64(len(pkgKeys)) {
					return nil, fmt.Errorf("counter file %s: invalid function index %d for %s", counterPath, fp.FuncIdx, cm.meta.Packages[fp.PkgIdx].Path)
				}
				key := pkgKeys[fp.FuncIdx]
				want := cm.wantCounters[fp.PkgIdx][fp.FuncIdx]
				if len(fp.Counters) != want {
					return nil, fmt.Errorf("counter file %s, %s: got %d counters, want %d", counterPath, PkgFuncKeyString(key), len(fp.Counters), want)
				}

				if existing, ok := profile.Counters[key]; ok {
					if err, _ := merger.MergeCounters(existing, fp.Counters); err != nil {
						return nil, fmt.Errorf("merging %s from %s: %w", PkgFuncKeyString(key), counterPath, err)
					}
				} else {
					n := len(fp.Counters)
					if len(countSlab) < n {
						slabSize := 2048
						if n > slabSize {
							slabSize = n
						}
						countSlab = make([]uint32, slabSize)
					}
					newCounts := countSlab[:n:n]
					countSlab = countSlab[n:]
					copy(newCounts, fp.Counters)
					profile.Counters[key] = newCounts
				}
			}
		}
	}

	if profile.Counters == nil {
		profile.Counters = make(map[PkgFuncKey][]uint32)
	}

	return profile, nil
}

func (l *BatchLoader) lookupCache(hash [16]byte) *cachedMeta {
	l.mu.RLock()
	cm := l.cache[hash]
	l.mu.RUnlock()
	return cm
}

func (l *BatchLoader) decodeAndCacheMeta(fsys fs.FS, metaPath string, wantHash [16]byte, checkHash bool) (*cachedMeta, error) {
	f, err := fsys.Open(metaPath)
	if err != nil {
		return nil, fmt.Errorf("opening meta file %s: %w", metaPath, err)
	}
	parsed, err := LoadMetaFile(f, metaPath)
	f.Close()
	if err != nil {
		return nil, fmt.Errorf("parsing meta file %s: %w", metaPath, err)
	}
	if checkHash && parsed.FileHash != wantHash {
		return nil, fmt.Errorf("meta file %s: header hash %x mismatches filename hash %x", metaPath, parsed.FileHash, wantHash)
	}
	if err := parsed.ValidateCounters(nil); err != nil {
		return nil, fmt.Errorf("metadata %s: %w", metaPath, err)
	}

	cm, err := buildCachedMeta(parsed)
	if err != nil {
		return nil, fmt.Errorf("indexing metadata %s: %w", metaPath, err)
	}

	l.mu.Lock()
	if l.cache == nil {
		l.cache = make(map[[16]byte]*cachedMeta)
	}
	if existing, ok := l.cache[parsed.FileHash]; ok {
		l.mu.Unlock()
		l.metaCacheHits.Add(1)
		return existing, nil
	}
	l.cache[parsed.FileHash] = cm
	l.mu.Unlock()
	l.metaDecodes.Add(1)
	return cm, nil
}

func buildCachedMeta(meta *MetaFile) (*cachedMeta, error) {
	functionKeys := make([][]PkgFuncKey, len(meta.Packages))
	wantCounters := make([][]int, len(meta.Packages))
	for i, pkg := range meta.Packages {
		functionKeys[i] = pkg.FunctionKeys()
		want := make([]int, len(pkg.Functions))
		for j, fn := range pkg.Functions {
			n, err := fn.NumCounters(meta.Granularity)
			if err != nil {
				return nil, err
			}
			want[j] = n
		}
		wantCounters[i] = want
	}
	return &cachedMeta{
		meta:         *meta,
		functionKeys: functionKeys,
		wantCounters: wantCounters,
	}, nil
}

func parseMetaFileName(name string) (string, bool) {
	const prefix = icoverage.MetaFilePref + "."
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	tag := name[len(prefix):]
	if tag == "" || strings.ContainsAny(tag, " \t\n\r") {
		return "", false
	}
	return tag, true
}

func isCounterFileName(name string) bool {
	const prefix = icoverage.CounterFilePref + "."
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rest := name[len(prefix):]
	// Format: <hash>.<pid>.<nanotime>
	firstDot := strings.IndexByte(rest, '.')
	if firstDot <= 0 {
		return false
	}
	afterHash := rest[firstDot+1:]
	secondDot := strings.IndexByte(afterHash, '.')
	if secondDot <= 0 || secondDot == len(afterHash)-1 {
		return false
	}
	return isAllDigits(afterHash[:secondDot]) && isAllDigits(afterHash[secondDot+1:])
}

func parseCounterFileHash(name string) ([16]byte, bool) {
	const prefix = icoverage.CounterFilePref + "."
	if !strings.HasPrefix(name, prefix) {
		return [16]byte{}, false
	}
	rest := name[len(prefix):]
	firstDot := strings.IndexByte(rest, '.')
	if firstDot <= 0 {
		return [16]byte{}, false
	}
	return parseHexHash(rest[:firstDot])
}

func parseHexHash(s string) ([16]byte, bool) {
	var h [16]byte
	if len(s) != 32 {
		return h, false
	}
	n, err := hex.Decode(h[:], []byte(s))
	if err != nil || n != 16 {
		return [16]byte{}, false
	}
	return h, true
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

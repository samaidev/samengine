// Package module provides ES Module (ESM) support for SamEngine.
// It handles module resolution, loading, caching, and linking.
package module

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/samaidev/samengine/pkg/compiler"
	"github.com/samaidev/samengine/pkg/parser"
	"github.com/samaidev/samengine/pkg/value"
	"github.com/samaidev/samengine/pkg/vm"
)

// Module represents a loaded ES module.
type Module struct {
	Source        string
	Namespace     *value.Object
	Status        ModuleStatus
	Exports       map[string]value.Value
	DefaultExport value.Value
}

// ModuleStatus represents the loading state of a module.
type ModuleStatus int

const (
	StatusUnlinked ModuleStatus = iota
	StatusLinking
	StatusLinked
	StatusEvaluating
	StatusEvaluated
)

// Resolver resolves module specifiers to source code.
type Resolver interface {
	Resolve(specifier string, referrer string) (string, error)
	Load(path string) (string, error)
}

// FileResolver resolves modules from the filesystem.
type FileResolver struct {
	BaseDir string
}

func NewFileResolver(baseDir string) *FileResolver {
	return &FileResolver{BaseDir: baseDir}
}

func (r *FileResolver) Resolve(specifier string, referrer string) (string, error) {
	var basePath string
	if filepath.IsAbs(specifier) {
		basePath = specifier
	} else if strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../") {
		refDir := filepath.Dir(referrer)
		basePath = filepath.Join(refDir, specifier)
	} else {
		basePath = filepath.Join(r.BaseDir, specifier)
	}
	if info, err := os.Stat(basePath); err == nil && !info.IsDir() {
		return basePath, nil
	}
	if _, err := os.Stat(basePath + ".js"); err == nil {
		return basePath + ".js", nil
	}
	if _, err := os.Stat(basePath + ".mjs"); err == nil {
		return basePath + ".mjs", nil
	}
	indexPath := filepath.Join(basePath, "index.js")
	if _, err := os.Stat(indexPath); err == nil {
		return indexPath, nil
	}
	return "", fmt.Errorf("Cannot resolve module '%s' from '%s'", specifier, referrer)
}

func (r *FileResolver) Load(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("Cannot load module '%s': %v", path, err)
	}
	return string(data), nil
}

// InMemoryResolver resolves modules from an in-memory map.
type InMemoryResolver struct {
	Modules map[string]string
}

func NewInMemoryResolver(modules map[string]string) *InMemoryResolver {
	return &InMemoryResolver{Modules: modules}
}

func (r *InMemoryResolver) Resolve(specifier string, referrer string) (string, error) {
	if _, ok := r.Modules[specifier]; ok {
		return specifier, nil
	}
	if _, ok := r.Modules[specifier+".js"]; ok {
		return specifier + ".js", nil
	}
	return "", fmt.Errorf("Cannot resolve module '%s'", specifier)
}

func (r *InMemoryResolver) Load(path string) (string, error) {
	if src, ok := r.Modules[path]; ok {
		return src, nil
	}
	return "", fmt.Errorf("Module '%s' not found", path)
}

// System manages module loading, caching, and linking.
type System struct {
	mu              sync.Mutex
	resolver        Resolver
	cache           map[string]*Module
	vm              *vm.VM
	currentReferrer string
	currentModule   *Module
}

// NewSystem creates a new module system with the given resolver.
func NewSystem(resolver Resolver, v *vm.VM) *System {
	return &System{
		resolver: resolver,
		cache:    make(map[string]*Module),
		vm:       v,
	}
}

// LoadModule loads and evaluates a module, returning its namespace.
func (s *System) LoadModule(specifier string, referrer string) (*Module, error) {
	// Phase 1: Resolve and check cache with lock
	s.mu.Lock()
	resolvedPath, err := s.resolver.Resolve(specifier, referrer)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	if mod, ok := s.cache[resolvedPath]; ok {
		s.mu.Unlock()
		return mod, nil
	}
	src, err := s.resolver.Load(resolvedPath)
	if err != nil {
		s.mu.Unlock()
		return nil, err
	}
	mod := &Module{
		Source:        resolvedPath,
		Namespace:     value.NewObject(),
		Status:        StatusEvaluating,
		Exports:       make(map[string]value.Value),
		DefaultExport: value.Undefined(),
	}
	s.cache[resolvedPath] = mod
	prevModule := s.currentModule
	prevReferrer := s.currentReferrer
	s.currentModule = mod
	s.currentReferrer = resolvedPath
	s.mu.Unlock()

	// Phase 2: Parse, compile, execute (NO lock held — allows reentrant imports)
	p := parser.New(src)
	prog, err := p.ParseProgram()
	if err != nil {
		return nil, fmt.Errorf("SyntaxError in module '%s': %v", specifier, err)
	}
	fn, err := compiler.Compile(prog)
	if err != nil {
		return nil, fmt.Errorf("CompileError in module '%s': %v", specifier, err)
	}
	_, err = s.vm.RunBytecode(fn)
	if err != nil {
		return nil, fmt.Errorf("RuntimeError in module '%s': %v", specifier, err)
	}

	// Phase 3: Restore context with lock
	s.mu.Lock()
	s.currentModule = prevModule
	s.currentReferrer = prevReferrer
	mod.Status = StatusEvaluated
	s.mu.Unlock()

	return mod, nil
}

// LoadModuleForInterpreter is called by the interpreter's OP_IMPORT handler.
func (s *System) LoadModuleForInterpreter(source string) value.Value {
	referrer := s.currentReferrer
	if referrer == "" {
		referrer = "."
	}
	mod, err := s.LoadModule(source, referrer)
	if err != nil || mod == nil {
		return value.ObjectVal(value.NewObject())
	}
	return value.ObjectVal(mod.Namespace)
}

// ExportValue is called by the interpreter's OP_EXPORT handler.
func (s *System) ExportValue(name string, val value.Value) {
	if s.currentModule != nil {
		s.currentModule.Exports[name] = val
		s.currentModule.Namespace.Set(name, val)
		if name == "default" {
			s.currentModule.DefaultExport = val
		}
	}
}

// SetExport sets a named export on a module.
func (s *System) SetExport(mod *Module, name string, val value.Value) {
	mod.Exports[name] = val
	mod.Namespace.Set(name, val)
}

// GetModule retrieves a cached module by path.
func (s *System) GetModule(path string) *Module {
	return s.cache[path]
}

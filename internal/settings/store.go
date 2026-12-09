package settings

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/jorden-parker/cc-settings/internal/jsondoc"
)

type Scope string

const (
	ScopeUser    Scope = "user"
	ScopeProject Scope = "project"
	ScopeLocal   Scope = "local"
	ScopeManaged Scope = "managed"
)

var (
	EditableScopes  = []Scope{ScopeUser, ScopeProject, ScopeLocal}
	AllScopes       = []Scope{ScopeUser, ScopeProject, ScopeLocal, ScopeManaged}
	precedenceOrder = []Scope{ScopeManaged, ScopeLocal, ScopeProject, ScopeUser}
)

const fileScopePrefix = "file:"

func FileScope(path string) Scope {
	return Scope(fileScopePrefix + filepath.Clean(path))
}

func (s Scope) IsFile() bool {
	return strings.HasPrefix(string(s), fileScopePrefix)
}

func (s Scope) filePath() string {
	return strings.TrimPrefix(string(s), fileScopePrefix)
}

func (s Scope) Name() string {
	if s.IsFile() {
		return s.Title()
	}
	return s.Title() + " settings"
}

func (s Scope) Title() string {
	if s.IsFile() {
		path := s.filePath()
		return filepath.Join(filepath.Base(filepath.Dir(path)), filepath.Base(path))
	}
	switch s {
	case ScopeUser:
		return "User"
	case ScopeProject:
		return "Project"
	case ScopeLocal:
		return "Local"
	case ScopeManaged:
		return "Managed"
	}
	return string(s)
}

type Environment struct {
	Home             string
	ConfigDirectory  string
	ProjectDirectory string
	RepositoryRoot   string
	OperatingSystem  string
}

type Locations struct {
	User         string
	Project      string
	Local        string
	Managed      string
	GlobalConfig string
	Files        []string
}

func DetectEnvironment(projectDirectory string) Environment {
	home, _ := os.UserHomeDir()
	if absolute, err := filepath.Abs(projectDirectory); err == nil {
		projectDirectory = absolute
	}
	return Environment{
		Home:             home,
		ConfigDirectory:  os.Getenv("CLAUDE_CONFIG_DIR"),
		ProjectDirectory: projectDirectory,
		RepositoryRoot:   mainCheckoutRoot(projectDirectory),
		OperatingSystem:  runtime.GOOS,
	}
}

func mainCheckoutRoot(directory string) string {
	command := exec.Command("git", "-C", directory, "rev-parse", "--path-format=absolute", "--git-common-dir")
	output, err := command.Output()
	if err != nil {
		return ""
	}
	commonDirectory := strings.TrimSpace(string(output))
	if filepath.Base(commonDirectory) != ".git" {
		return ""
	}
	return filepath.Dir(commonDirectory)
}

func Locate(environment Environment) Locations {
	configDirectory := environment.ConfigDirectory
	globalConfig := filepath.Join(environment.Home, ".claude.json")
	if configDirectory == "" {
		configDirectory = filepath.Join(environment.Home, ".claude")
	} else {
		globalConfig = filepath.Join(configDirectory, ".claude.json")
	}
	localDirectory := environment.ProjectDirectory
	if environment.RepositoryRoot != "" && environment.RepositoryRoot != environment.Home && environment.OperatingSystem != "windows" {
		localDirectory = environment.RepositoryRoot
	}
	managed := "/etc/claude-code/managed-settings.json"
	switch environment.OperatingSystem {
	case "darwin":
		managed = "/Library/Application Support/ClaudeCode/managed-settings.json"
	case "windows":
		managed = `C:\Program Files\ClaudeCode\managed-settings.json`
	}
	return Locations{
		User:         filepath.Join(configDirectory, "settings.json"),
		Project:      filepath.Join(environment.ProjectDirectory, ".claude", "settings.json"),
		Local:        filepath.Join(localDirectory, ".claude", "settings.local.json"),
		Managed:      managed,
		GlobalConfig: globalConfig,
	}
}

type File struct {
	Scope       Scope
	Path        string
	Exists      bool
	Err         error
	Unavailable string
	ReadOnly    bool
	saved       *jsondoc.Object
	working     *jsondoc.Object
	operations  []operation
}

type operation struct {
	path  []string
	value any
	unset bool
}

func (o operation) apply(document *jsondoc.Object) error {
	if o.unset {
		jsondoc.Remove(document, o.path)
		return nil
	}
	return jsondoc.Assign(document, o.path, jsondoc.Clone(o.value))
}

type Change struct {
	Scope Scope
	Path  []string
	Value any
	Unset bool
}

type Store struct {
	locations    Locations
	fileScopes   []Scope
	files        map[Scope]*File
	globalConfig *jsondoc.Object
}

func Open(locations Locations) *Store {
	store := &Store{locations: locations, files: map[Scope]*File{}}
	for _, path := range locations.Files {
		scope := store.ScopeForFile(path)
		if scope.IsFile() && !slices.Contains(store.fileScopes, scope) {
			store.fileScopes = append(store.fileScopes, scope)
		}
	}
	store.Reload()
	return store
}

func (s *Store) standardPaths() map[Scope]string {
	return map[Scope]string{
		ScopeUser:    s.locations.User,
		ScopeProject: s.locations.Project,
		ScopeLocal:   s.locations.Local,
		ScopeManaged: s.locations.Managed,
	}
}

func (s *Store) ScopeForFile(path string) Scope {
	standardPaths := s.standardPaths()
	for _, scope := range AllScopes {
		if filepath.Clean(standardPaths[scope]) == filepath.Clean(path) {
			return scope
		}
	}
	return FileScope(path)
}

func (s *Store) NamedScopes() []Scope {
	var named []Scope
	for _, path := range s.locations.Files {
		if scope := s.ScopeForFile(path); !slices.Contains(named, scope) {
			named = append(named, scope)
		}
	}
	return named
}

func (s *Store) Scopes() []Scope {
	return append(append([]Scope{}, AllScopes...), s.fileScopes...)
}

func (s *Store) editableScopes() []Scope {
	return append(append([]Scope{}, EditableScopes...), s.fileScopes...)
}

func (s *Store) Locations() Locations {
	return s.locations
}

func (s *Store) Reload() {
	paths := s.standardPaths()
	for _, scope := range s.fileScopes {
		paths[scope] = scope.filePath()
	}
	for _, scope := range s.Scopes() {
		file := &File{Scope: scope, Path: paths[scope], ReadOnly: scope == ScopeManaged}
		if scope == ScopeProject && paths[scope] == s.locations.User {
			file.Unavailable = "the current directory is your home directory, so this would be the user file"
		}
		file.saved, file.Exists, file.Err = readDocument(file.Path)
		if file.saved == nil {
			file.saved = jsondoc.NewObject()
		}
		file.working = jsondoc.Clone(file.saved).(*jsondoc.Object)
		s.files[scope] = file
	}
	s.globalConfig, _, _ = readDocument(s.locations.GlobalConfig)
}

func readDocument(path string) (*jsondoc.Object, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	document, err := jsondoc.ParseObject(data)
	if err != nil {
		return nil, true, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	return document, true, nil
}

func (s *Store) File(scope Scope) *File {
	return s.files[scope]
}

func (s *Store) editableFile(scope Scope) (*File, error) {
	file := s.files[scope]
	switch {
	case file == nil:
		return nil, fmt.Errorf("unknown scope %q", scope)
	case file.ReadOnly:
		return nil, fmt.Errorf("%s settings are read-only", scope.Title())
	case file.Unavailable != "":
		return nil, fmt.Errorf("%s settings are unavailable: %s", scope.Title(), file.Unavailable)
	case file.Err != nil:
		return nil, file.Err
	}
	return file, nil
}

func (s *Store) CanEdit(scope Scope) error {
	_, err := s.editableFile(scope)
	return err
}

func (s *Store) Value(scope Scope, path []string) (any, bool) {
	file := s.files[scope]
	if file == nil || file.Unavailable != "" {
		return nil, false
	}
	return jsondoc.Lookup(file.working, path)
}

func (s *Store) SavedValue(scope Scope, path []string) (any, bool) {
	file := s.files[scope]
	if file == nil || file.Unavailable != "" {
		return nil, false
	}
	return jsondoc.Lookup(file.saved, path)
}

func (s *Store) ObjectKeys(scope Scope, path []string) []string {
	value, found := s.Value(scope, path)
	object, isObject := value.(*jsondoc.Object)
	if !found || !isObject {
		return nil
	}
	return object.Keys()
}

func (s *Store) UnknownTopLevelKeys(scope Scope, known map[string]bool) []string {
	var unknown []string
	for _, key := range s.ObjectKeys(scope, nil) {
		if !known[key] {
			unknown = append(unknown, key)
		}
	}
	return unknown
}

func samePath(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func (f *File) record(next operation) error {
	if err := next.apply(f.working); err != nil {
		return err
	}
	kept := f.operations[:0]
	for _, existing := range f.operations {
		if !samePath(existing.path, next.path) {
			kept = append(kept, existing)
		}
	}
	f.operations = append(kept, next)
	f.dropOperationsThatMatchSavedState()
	return nil
}

func (f *File) dropOperationsThatMatchSavedState() {
	kept := f.operations[:0]
	for _, existing := range f.operations {
		if f.differsFromSaved(existing.path) {
			kept = append(kept, existing)
		}
	}
	f.operations = kept
}

func (f *File) differsFromSaved(path []string) bool {
	workingValue, inWorking := jsondoc.Lookup(f.working, path)
	savedValue, inSaved := jsondoc.Lookup(f.saved, path)
	if inWorking != inSaved {
		return true
	}
	return inWorking && !jsondoc.Equal(workingValue, savedValue)
}

func (f *File) rebuildWorking() {
	f.working = jsondoc.Clone(f.saved).(*jsondoc.Object)
	for _, existing := range f.operations {
		existing.apply(f.working)
	}
}

func (s *Store) Set(scope Scope, path []string, value any) error {
	file, err := s.editableFile(scope)
	if err != nil {
		return err
	}
	return file.record(operation{path: append([]string{}, path...), value: value})
}

func (s *Store) Unset(scope Scope, path []string) error {
	file, err := s.editableFile(scope)
	if err != nil {
		return err
	}
	return file.record(operation{path: append([]string{}, path...), unset: true})
}

func (s *Store) Revert(scope Scope, path []string) {
	file := s.files[scope]
	if file == nil {
		return
	}
	kept := file.operations[:0]
	for _, existing := range file.operations {
		if !samePath(existing.path, path) {
			kept = append(kept, existing)
		}
	}
	file.operations = kept
	file.rebuildWorking()
}

func (s *Store) RevertAll() {
	for _, file := range s.files {
		file.operations = nil
		file.rebuildWorking()
	}
}

func (s *Store) IsModified(scope Scope, path []string) bool {
	file := s.files[scope]
	return file != nil && file.differsFromSaved(path)
}

func (s *Store) Pending() []Change {
	var changes []Change
	for _, scope := range s.editableScopes() {
		for _, existing := range s.files[scope].operations {
			changes = append(changes, Change{Scope: scope, Path: existing.path, Value: existing.value, Unset: existing.unset})
		}
	}
	return changes
}

func (s *Store) PendingCount() int {
	return len(s.Pending())
}

func (s *Store) Effective(path []string) (any, Scope, bool) {
	for _, scope := range precedenceOrder {
		if value, found := s.Value(scope, path); found {
			return value, scope, true
		}
	}
	return nil, "", false
}

func (s *Store) ScopesSetting(path []string) []Scope {
	var scopes []Scope
	for _, scope := range AllScopes {
		if _, found := s.Value(scope, path); found {
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

func (s *Store) GlobalConfigValue(key string) (any, bool) {
	if s.globalConfig == nil {
		return nil, false
	}
	return s.globalConfig.Get(key)
}

func (s *Store) Save() ([]string, error) {
	var written []string
	for _, scope := range s.editableScopes() {
		file := s.files[scope]
		if len(file.operations) == 0 {
			continue
		}
		if err := file.save(); err != nil {
			return written, err
		}
		written = append(written, file.Path)
	}
	return written, nil
}

func (f *File) save() error {
	destination := f.Path
	if resolved, err := filepath.EvalSymlinks(f.Path); err == nil {
		destination = resolved
	}
	existing, readErr := os.ReadFile(destination)
	fileExists := readErr == nil
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	}
	current := jsondoc.NewObject()
	if fileExists {
		parsed, err := jsondoc.ParseObject(existing)
		if err != nil {
			return fmt.Errorf("%s changed on disk and is no longer valid JSON; fix it before saving: %w", f.Path, err)
		}
		current = parsed
	}
	for _, pending := range f.operations {
		if err := pending.apply(current); err != nil {
			return fmt.Errorf("%s: %w", f.Path, err)
		}
	}
	content := jsondoc.Format(current)
	if fileExists && len(bytes.TrimSpace(existing)) > 0 && !bytes.HasSuffix(existing, []byte("\n")) {
		content = bytes.TrimSuffix(content, []byte("\n"))
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(destination); err == nil {
		mode = info.Mode().Perm()
	}
	if err := writeAtomically(destination, content, mode); err != nil {
		return err
	}
	f.Exists = true
	f.saved = current
	f.operations = nil
	f.rebuildWorking()
	return nil
}

func writeAtomically(destination string, content []byte, mode os.FileMode) error {
	directory := filepath.Dir(destination)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".cc-settings-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	cleanup := func(cause error) error {
		temporary.Close()
		os.Remove(temporaryPath)
		return cause
	}
	if _, err := temporary.Write(content); err != nil {
		return cleanup(err)
	}
	if err := temporary.Chmod(mode); err != nil {
		return cleanup(err)
	}
	if err := temporary.Sync(); err != nil {
		return cleanup(err)
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporaryPath)
		return err
	}
	if err := os.Rename(temporaryPath, destination); err != nil {
		os.Remove(temporaryPath)
		return err
	}
	return nil
}

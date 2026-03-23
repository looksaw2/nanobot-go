// Package tools provides built-in tool implementations.
package tools

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ReadFileTool reads a file's contents.
type ReadFileTool struct {
	Workspace  string
	AllowedDir string
}

func (t *ReadFileTool) Name() string { return "read_file" }

func (t *ReadFileTool) Description() string {
	return "Read the contents of a file. Returns the file content as text."
}

func (t *ReadFileTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the file to read. Relative paths are resolved against the workspace.",
			},
			"offset": map[string]interface{}{
				"type":        "integer",
				"description": "Line number to start reading from (1-indexed, optional).",
			},
			"limit": map[string]interface{}{
				"type":        "integer",
				"description": "Maximum number of lines to read (optional).",
			},
		},
		"required": []string{"path"},
	}
}

func (t *ReadFileTool) Execute(args map[string]interface{}) (string, error) {
	path, _ := args["path"].(string)
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	path = t.resolvePath(path)
	if err := t.checkAccess(path); err != nil {
		return "", err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading file: %w", err)
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	offset := 0
	if v, ok := args["offset"].(float64); ok && v > 0 {
		offset = int(v) - 1
		if offset >= len(lines) {
			return "", fmt.Errorf("offset %d exceeds file length %d", int(v), len(lines))
		}
		lines = lines[offset:]
	}

	if v, ok := args["limit"].(float64); ok && v > 0 {
		limit := int(v)
		if limit < len(lines) {
			lines = lines[:limit]
		}
	}

	// Add line numbers like cat -n
	var sb strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&sb, "%4d\t%s\n", offset+i+1, line)
	}
	return sb.String(), nil
}

// WriteFileTool writes content to a file.
type WriteFileTool struct {
	Workspace  string
	AllowedDir string
}

func (t *WriteFileTool) Name() string { return "write_file" }

func (t *WriteFileTool) Description() string {
	return "Write content to a file. Creates the file if it doesn't exist, overwrites if it does."
}

func (t *WriteFileTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the file to write.",
			},
			"content": map[string]interface{}{
				"type":        "string",
				"description": "Content to write to the file.",
			},
		},
		"required": []string{"path", "content"},
	}
}

func (t *WriteFileTool) Execute(args map[string]interface{}) (string, error) {
	path, _ := args["path"].(string)
	content, _ := args["content"].(string)
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	path = t.resolvePath(path)
	if err := t.checkAccess(path); err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", fmt.Errorf("creating directory: %w", err)
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("writing file: %w", err)
	}

	return fmt.Sprintf("Written %d bytes to %s", len(content), path), nil
}

// EditFileTool replaces exact string occurrences in a file.
type EditFileTool struct {
	Workspace  string
	AllowedDir string
}

func (t *EditFileTool) Name() string { return "edit_file" }

func (t *EditFileTool) Description() string {
	return "Edit a file by replacing an exact string with new content. The old_string must match exactly (including whitespace)."
}

func (t *EditFileTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the file to edit.",
			},
			"old_string": map[string]interface{}{
				"type":        "string",
				"description": "Exact string to find and replace. Must be unique in the file.",
			},
			"new_string": map[string]interface{}{
				"type":        "string",
				"description": "String to replace the old_string with.",
			},
		},
		"required": []string{"path", "old_string", "new_string"},
	}
}

func (t *EditFileTool) Execute(args map[string]interface{}) (string, error) {
	path, _ := args["path"].(string)
	oldStr, _ := args["old_string"].(string)
	newStr, _ := args["new_string"].(string)
	if path == "" {
		return "", fmt.Errorf("path is required")
	}
	path = t.resolvePath(path)
	if err := t.checkAccess(path); err != nil {
		return "", err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading file: %w", err)
	}

	content := string(data)
	count := strings.Count(content, oldStr)
	if count == 0 {
		return "", fmt.Errorf("old_string not found in %s", path)
	}
	if count > 1 {
		return "", fmt.Errorf("old_string is not unique in %s (found %d occurrences)", path, count)
	}

	newContent := strings.Replace(content, oldStr, newStr, 1)
	if err := os.WriteFile(path, []byte(newContent), 0644); err != nil {
		return "", fmt.Errorf("writing file: %w", err)
	}

	return fmt.Sprintf("Successfully edited %s", path), nil
}

// ListDirTool lists directory contents.
type ListDirTool struct {
	Workspace  string
	AllowedDir string
}

func (t *ListDirTool) Name() string { return "list_dir" }

func (t *ListDirTool) Description() string {
	return "List the contents of a directory, showing files and subdirectories with metadata."
}

func (t *ListDirTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"path": map[string]interface{}{
				"type":        "string",
				"description": "Path to the directory to list. Defaults to workspace root.",
			},
			"recursive": map[string]interface{}{
				"type":        "boolean",
				"description": "Whether to list recursively (default: false).",
			},
		},
		"required": []string{},
	}
}

func (t *ListDirTool) Execute(args map[string]interface{}) (string, error) {
	path, _ := args["path"].(string)
	if path == "" {
		path = t.Workspace
	}
	path = t.resolvePath(path)

	recursive, _ := args["recursive"].(bool)

	var sb strings.Builder
	if recursive {
		err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			rel, _ := filepath.Rel(path, p)
			if d.IsDir() {
				fmt.Fprintf(&sb, "%s/\n", rel)
			} else {
				info, _ := d.Info()
				fmt.Fprintf(&sb, "%s (%d bytes)\n", rel, info.Size())
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	} else {
		entries, err := os.ReadDir(path)
		if err != nil {
			return "", fmt.Errorf("listing directory: %w", err)
		}
		for _, e := range entries {
			if e.IsDir() {
				fmt.Fprintf(&sb, "%s/\n", e.Name())
			} else {
				info, _ := e.Info()
				fmt.Fprintf(&sb, "%s (%d bytes)\n", e.Name(), info.Size())
			}
		}
	}

	if sb.Len() == 0 {
		return "(empty directory)", nil
	}
	return sb.String(), nil
}

// GlobFilesTool finds files matching a pattern.
type GlobFilesTool struct {
	Workspace  string
	AllowedDir string
}

func (t *GlobFilesTool) Name() string { return "glob_files" }

func (t *GlobFilesTool) Description() string {
	return "Find files matching a glob pattern."
}

func (t *GlobFilesTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"pattern": map[string]interface{}{
				"type":        "string",
				"description": "Glob pattern (e.g., '**/*.go', 'src/**/*.ts').",
			},
			"base_dir": map[string]interface{}{
				"type":        "string",
				"description": "Base directory for the search (default: workspace).",
			},
		},
		"required": []string{"pattern"},
	}
}

func (t *GlobFilesTool) Execute(args map[string]interface{}) (string, error) {
	pattern, _ := args["pattern"].(string)
	if pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}

	baseDir := t.Workspace
	if bd, ok := args["base_dir"].(string); ok && bd != "" {
		baseDir = t.resolvePath(bd)
	}

	var matches []string
	err := filepath.WalkDir(baseDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(baseDir, path)
		matched, _ := filepath.Match(pattern, rel)
		if !matched {
			// Also try matching just the filename
			matched, _ = filepath.Match(pattern, d.Name())
		}
		if matched {
			matches = append(matches, rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}

	if len(matches) == 0 {
		return "No files found matching pattern: " + pattern, nil
	}
	return strings.Join(matches, "\n"), nil
}

// GrepFilesTool searches file contents.
type GrepFilesTool struct {
	Workspace  string
	AllowedDir string
}

func (t *GrepFilesTool) Name() string { return "grep_files" }

func (t *GrepFilesTool) Description() string {
	return "Search for a pattern in files. Returns matching lines with file paths and line numbers."
}

func (t *GrepFilesTool) Parameters() map[string]interface{} {
	return map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"pattern": map[string]interface{}{
				"type":        "string",
				"description": "String or regex pattern to search for.",
			},
			"path": map[string]interface{}{
				"type":        "string",
				"description": "File or directory to search in (default: workspace).",
			},
			"glob": map[string]interface{}{
				"type":        "string",
				"description": "Glob pattern to filter files (e.g., '*.go').",
			},
		},
		"required": []string{"pattern"},
	}
}

func (t *GrepFilesTool) Execute(args map[string]interface{}) (string, error) {
	pattern, _ := args["pattern"].(string)
	if pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}

	searchPath := t.Workspace
	if p, ok := args["path"].(string); ok && p != "" {
		searchPath = t.resolvePath(p)
	}

	globPattern, _ := args["glob"].(string)

	var results strings.Builder
	count := 0
	maxResults := 200

	err := filepath.WalkDir(searchPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if globPattern != "" {
			matched, _ := filepath.Match(globPattern, d.Name())
			if !matched {
				return nil
			}
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if strings.Contains(line, pattern) {
				rel, _ := filepath.Rel(searchPath, path)
				fmt.Fprintf(&results, "%s:%d: %s\n", rel, i+1, line)
				count++
				if count >= maxResults {
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	if err != nil && err != filepath.SkipAll {
		return "", err
	}

	if count == 0 {
		return "No matches found for: " + pattern, nil
	}
	if count >= maxResults {
		results.WriteString(fmt.Sprintf("... (showing first %d matches)\n", maxResults))
	}
	return results.String(), nil
}

// Helper methods shared by filesystem tools
func resolvePath(base, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

func checkAccess(allowedDir, path string) error {
	if allowedDir == "" {
		return nil
	}
	absAllowed, _ := filepath.Abs(allowedDir)
	absPath, _ := filepath.Abs(path)
	if !strings.HasPrefix(absPath, absAllowed) {
		return fmt.Errorf("access denied: %s is outside allowed directory %s", path, allowedDir)
	}
	return nil
}

func (t *ReadFileTool) resolvePath(path string) string  { return resolvePath(t.Workspace, path) }
func (t *ReadFileTool) checkAccess(path string) error   { return checkAccess(t.AllowedDir, path) }
func (t *WriteFileTool) resolvePath(path string) string { return resolvePath(t.Workspace, path) }
func (t *WriteFileTool) checkAccess(path string) error  { return checkAccess(t.AllowedDir, path) }
func (t *EditFileTool) resolvePath(path string) string  { return resolvePath(t.Workspace, path) }
func (t *EditFileTool) checkAccess(path string) error   { return checkAccess(t.AllowedDir, path) }
func (t *ListDirTool) resolvePath(path string) string   { return resolvePath(t.Workspace, path) }
func (t *GlobFilesTool) resolvePath(path string) string { return resolvePath(t.Workspace, path) }
func (t *GrepFilesTool) resolvePath(path string) string { return resolvePath(t.Workspace, path) }

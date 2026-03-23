// Package tools defines the Tool interface and registry.
package tools

import "fmt"

// Tool is the interface that all tools must implement.
type Tool interface {
	// Name returns the tool's unique identifier.
	Name() string
	// Description returns a human-readable description.
	Description() string
	// Parameters returns the JSON schema for the tool's parameters.
	Parameters() map[string]interface{}
	// Execute runs the tool with the given arguments.
	Execute(args map[string]interface{}) (string, error)
}

// Definition is the OpenAI-compatible tool schema.
type Definition struct {
	Type     string         `json:"type"`
	Function FunctionSchema `json:"function"`
}

// FunctionSchema is the function definition within a tool.
type FunctionSchema struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// Registry holds registered tools.
type Registry struct {
	tools map[string]Tool
	order []string
}

// NewRegistry creates a new tool registry.
func NewRegistry() *Registry {
	return &Registry{
		tools: make(map[string]Tool),
	}
}

// Register adds a tool to the registry.
func (r *Registry) Register(t Tool) {
	if _, exists := r.tools[t.Name()]; !exists {
		r.order = append(r.order, t.Name())
	}
	r.tools[t.Name()] = t
}

// Get returns a tool by name.
func (r *Registry) Get(name string) Tool {
	return r.tools[name]
}

// GetDefinitions returns OpenAI-compatible tool definitions.
func (r *Registry) GetDefinitions() []Definition {
	defs := make([]Definition, 0, len(r.order))
	for _, name := range r.order {
		t := r.tools[name]
		defs = append(defs, Definition{
			Type: "function",
			Function: FunctionSchema{
				Name:        t.Name(),
				Description: t.Description(),
				Parameters:  t.Parameters(),
			},
		})
	}
	return defs
}

// Execute runs a tool by name with given arguments.
func (r *Registry) Execute(name string, args map[string]interface{}) (string, error) {
	t, ok := r.tools[name]
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", name)
	}
	result, err := t.Execute(args)
	if err != nil {
		return fmt.Sprintf("Error: %v", err), nil // Return error as string, don't fail
	}
	return result, nil
}

// Names returns all registered tool names.
func (r *Registry) Names() []string {
	return r.order
}

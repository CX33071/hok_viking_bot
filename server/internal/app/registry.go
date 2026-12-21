package app

// Module describes a module registered in the modular monolith.
// Modules can add routes during application assembly without owning the
// process entry point.
type Module interface {
	Name() string
}

type Registry struct {
	modules []Module
}

func NewRegistry(modules ...Module) *Registry {
	return &Registry{modules: modules}
}

func (r *Registry) Modules() []Module {
	modules := make([]Module, len(r.modules))
	copy(modules, r.modules)
	return modules
}

// ExampleModule is used by the server entry point to demonstrate module
// registration. Business modules should replace it with their own package.
type ExampleModule struct{}

func (ExampleModule) Name() string { return "example" }

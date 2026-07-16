package alpacaapi

type parameter struct {
	Name     string
	Location string
	Explode  bool
}

type operation struct {
	ID          string
	ToolName    string
	Toolset     string
	Spec        string
	Method      string
	Path        string
	Parameters  []parameter
	HasJSONBody bool
	WrapResult  bool
}

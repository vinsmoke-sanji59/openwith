package domain

// BindingSource 说明该处理程序的来源，用于展示与诊断。
type BindingSource string

const (
	SourceNone          BindingSource = "none"
	SourceUser          BindingSource = "user"
	SourceSystemDefault BindingSource = "system-default"
)

// App 是一个可打开某目标的应用。
type App struct {
	BundleID string `json:"bundle_id"`
	Name     string `json:"name"`
	Path     string `json:"path"`
}

// Handler 是某个目标的默认处理程序。
type Handler struct {
	Target   Target
	BundleID string
	AppName  string
	AppPath  string
	Source   BindingSource
}

// IsNone 表示该目标没有默认处理程序。
func (h Handler) IsNone() bool { return h.BundleID == "" }

// Binding 是列表中的一行。
type Binding struct {
	Target     Target   `json:"target"`
	Kind       string   `json:"kind"`
	Value      string   `json:"value"`
	Extensions []string `json:"extensions,omitempty"`
	UTI        string   `json:"uti,omitempty"`
	BundleID   string   `json:"bundle_id,omitempty"`
	AppName    string   `json:"app_name,omitempty"`
	AppPath    string   `json:"app_path,omitempty"`
	Source     string   `json:"source"`
	Candidates int      `json:"candidates"` // -1 表示未查询
	Stale      bool     `json:"stale"`
}

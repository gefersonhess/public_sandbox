package contract

type Nullability string

const (
	NullableYes     Nullability = "yes"
	NullableNo      Nullability = "no"
	NullableUnknown Nullability = "unknown"
)

type Schema struct {
	Type       string             `json:"type"`
	Nullable   Nullability        `json:"nullable,omitempty"`
	StrictNull bool               `json:"strictNull,omitempty"`
	StrictEnum bool               `json:"strictEnum,omitempty"`
	Enum       []string           `json:"enum,omitempty"`
	Properties map[string]*Schema `json:"properties,omitempty"`
	Items      *Schema            `json:"items,omitempty"`
}

type Endpoint struct {
	Method   string  `json:"method"`
	Path     string  `json:"path"`
	Request  *Schema `json:"request,omitempty"`
	Response *Schema `json:"response,omitempty"`
	Source   string  `json:"source"`
}

type Call struct {
	Method    string  `json:"method"`
	ConfigKey string  `json:"configKey"`
	Path      string  `json:"path"`
	Response  *Schema `json:"response,omitempty"`
	Source    string  `json:"source"`
}

type Unresolved struct {
	Method string `json:"method"`
	Reason string `json:"reason"`
	Source string `json:"source"`
}

type Service struct {
	Service    string       `json:"service"`
	Language   string       `json:"language"`
	Provides   []Endpoint   `json:"provides"`
	Calls      []Call       `json:"calls"`
	Unresolved []Unresolved `json:"unresolved"`
}

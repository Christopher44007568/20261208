package server

// ParamSpec describes one transition-controlled parameter for a given
// request version. The client only uses values echoed by the server,
// which keeps local debugging and request versions aligned.
type ParamSpec struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	Step    float64 `json:"step"`
	RampMs  int     `json:"rampMs"`
}

// TransitionConfig is the versioned payload returned by /api/transitions.
type TransitionConfig struct {
	Version  string               `json:"version"`
	Params   map[string]ParamSpec `json:"params"`
	Coalesce struct {
		Strategy string `json:"strategy"`
		WindowMs int    `json:"windowMs"`
	} `json:"coalesce"`
	Staging struct {
		OwnerScoped bool `json:"ownerScoped"`
	} `json:"staging"`
}

// transitionConfigs is keyed by request version. Adding a new version is a
// pure data change; unknown versions are rejected by the handler.
var transitionConfigs = map[string]TransitionConfig{
	"v1": buildConfig("v1", map[string]ParamSpec{
		"gain":    {Min: 0, Max: 1, Default: 0.8, Step: 0.01, RampMs: 120},
		"pan":     {Min: -1, Max: 1, Default: 0, Step: 0.01, RampMs: 160},
		"lowpass": {Min: 200, Max: 12000, Default: 8000, Step: 50, RampMs: 220},
	}),
	"v2": buildConfig("v2", map[string]ParamSpec{
		"gain":    {Min: 0, Max: 1, Default: 0.6, Step: 0.01, RampMs: 90},
		"pan":     {Min: -1, Max: 1, Default: 0, Step: 0.01, RampMs: 120},
		"lowpass": {Min: 150, Max: 16000, Default: 10000, Step: 50, RampMs: 160},
	}),
}

func buildConfig(version string, params map[string]ParamSpec) TransitionConfig {
	cfg := TransitionConfig{Version: version, Params: params}
	cfg.Coalesce.Strategy = "latest"
	cfg.Coalesce.WindowMs = 40
	cfg.Staging.OwnerScoped = true
	return cfg
}

// Source describes a local test audio source.
type Source struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	URL   string `json:"url"`
	Loop  bool   `json:"loop"`
}

var sources = []Source{
	{ID: "src-a", Label: "正弦测试音 440Hz", URL: "/audio/src-a.wav", Loop: true},
	{ID: "src-b", Label: "双音颤声 220/330Hz", URL: "/audio/src-b.wav", Loop: true},
}

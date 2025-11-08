package model

type EndpointConfig struct {
	Path     string                            `json:"path"`
	Method   string                            `json:"method"`
	Request  RequestSpec                       `json:"request"`
	Execute  map[string]map[string]interface{} `json:"execute,omitempty"`
	Response EndpointResponse                  `json:"response"`
}

type RequestSpec struct {
	Headers map[string]string `json:"headers,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	Body    map[string]string `json:"body,omitempty"`
}

type EndpointResponse struct {
	Status int               `json:"status"`
	Body   map[string]string `json:"body"`
}

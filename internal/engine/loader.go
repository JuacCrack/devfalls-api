package engine

import (
	"encoding/json"
	"os"

	"DevFallsAPIv2/internal/model"
)

func LoadEndpoints(path string) ([]model.EndpointConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var endpoints []model.EndpointConfig
	if err := json.Unmarshal(data, &endpoints); err != nil {
		return nil, err
	}

	return endpoints, nil
}

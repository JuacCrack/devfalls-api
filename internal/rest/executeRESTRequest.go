package rest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func ExecuteRESTRequest(url string, config interface{}, values map[string]string) (map[string]interface{}, error) {
	method := "GET"
	if m, ok := config.(map[string]interface{})["method"].(string); ok {
		method = strings.ToUpper(m)
	}

	headers := map[string]string{}
	if h, ok := config.(map[string]interface{})["headers"].(map[string]interface{}); ok {
		for k, v := range h {
			headers[k] = fmt.Sprint(v)
		}
	}

	var body io.Reader
	if b, ok := config.(map[string]interface{})["body"].(map[string]interface{}); ok {
		interpolated := interpolateMap(b, values)
		jsonBytes, err := json.Marshal(interpolated)
		if err != nil {
			return nil, fmt.Errorf("error marshaling body: %w", err)
		}
		body = bytes.NewReader(jsonBytes)
	}

	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, fmt.Errorf("error creando request: %w", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error ejecutando request: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error leyendo response: %w", err)
	}

	var result interface{}
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return nil, fmt.Errorf("error parseando JSON: %w", err)
	}

	resMap, ok := result.(map[string]interface{})
	if !ok {
		return map[string]interface{}{"_root": result}, nil
	}

	return resMap, nil

}

func interpolateMap(m map[string]interface{}, values map[string]string) map[string]interface{} {
	res := make(map[string]interface{})
	for k, v := range m {
		switch vv := v.(type) {
		case string:
			res[k] = replacePlaceholders(vv, values)
		case map[string]interface{}:
			res[k] = interpolateMap(vv, values)
		case []interface{}:
			arr := []interface{}{}
			for _, item := range vv {
				if s, ok := item.(string); ok {
					arr = append(arr, replacePlaceholders(s, values))
				} else if mm, ok := item.(map[string]interface{}); ok {
					arr = append(arr, interpolateMap(mm, values))
				} else {
					arr = append(arr, item)
				}
			}
			res[k] = arr
		default:
			res[k] = v
		}
	}
	return res
}

func replacePlaceholders(s string, values map[string]string) string {
	for k, v := range values {
		placeholder := "{{" + k + "}}"
		s = strings.ReplaceAll(s, placeholder, v)
	}
	return s
}

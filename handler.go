package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"DevFallsAPIv2/internal/db"
	"DevFallsAPIv2/internal/model"
	"DevFallsAPIv2/internal/rest"
)

type compiledEndpoint struct {
	config      model.EndpointConfig
	paramRegex  map[string]*regexp.Regexp
	headerRegex map[string]*regexp.Regexp
	bodyRegex   map[string]*regexp.Regexp
}

func CompileEndpoint(cfg model.EndpointConfig) (compiledEndpoint, error) {
	compileMap := func(m map[string]string) (map[string]*regexp.Regexp, error) {
		rx := make(map[string]*regexp.Regexp)
		for k, pattern := range m {
			compiled, err := regexp.Compile(pattern)
			if err != nil {
				return nil, fmt.Errorf("regex inválida para %s: %w", k, err)
			}
			rx[k] = compiled
		}
		return rx, nil
	}

	paramRx, err := compileMap(cfg.Request.Params)
	if err != nil {
		return compiledEndpoint{}, err
	}
	headerRx, err := compileMap(cfg.Request.Headers)
	if err != nil {
		return compiledEndpoint{}, err
	}
	bodyRx, err := compileMap(cfg.Request.Body)
	if err != nil {
		return compiledEndpoint{}, err
	}

	return compiledEndpoint{
		config:      cfg,
		paramRegex:  paramRx,
		headerRegex: headerRx,
		bodyRegex:   bodyRx,
	}, nil
}

func HandleDynamicCompiled(ep compiledEndpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := ep.config
		fmt.Printf("DEBUG: request %s %s\n", r.Method, r.URL.Path)

		if r.Method != cfg.Method {
			fmt.Println("DEBUG: método no permitido")
			jsonError(w, "método no permitido", http.StatusMethodNotAllowed)
			return
		}

		values, valErr := validateRequest(r, ep)
		fmt.Printf("DEBUG: valores validados: %v\n", values)
		if valErr != nil {
			fmt.Println("DEBUG: error en validación:", valErr)
			jsonError(w, valErr.Error(), http.StatusBadRequest)
			return
		}

		results := make(map[string]interface{})

		for key, fn := range cfg.Execute {
			fmt.Printf("DEBUG: ejecutando key: %s\n", key)

			// --- DB ---
			if dbArgs, ok := fn["db"]; ok {
				args, ok := dbArgs.([]interface{})
				if !ok || len(args) != 2 {
					jsonError(w, fmt.Sprintf("ejecutar '%s': argumentos inválidos", key), http.StatusBadRequest)
					return
				}

				dbname, ok1 := args[0].(string)
				query, ok2 := args[1].(string)
				if !ok1 || !ok2 {
					jsonError(w, fmt.Sprintf("ejecutar '%s': argumentos inválidos", key), http.StatusBadRequest)
					return
				}

				queryInterpoladaRaw := interpolateValue(query, values, results)
				queryInterpolada, ok := queryInterpoladaRaw.(string)
				if !ok {
					jsonError(w, "error interpolando query: no es string", http.StatusInternalServerError)
					return
				}
				rows, dbErr := executeDBQuery(dbname, queryInterpolada, values)
				fmt.Printf("DEBUG: filas DB: %v, err: %v\n", rows, dbErr)
				if dbErr != nil {
					jsonError(w, dbErr.Error(), http.StatusInternalServerError)
					return
				}

				if len(rows) == 0 {
					jsonError(w, fmt.Sprintf("sin resultados para '%s'", key), http.StatusNotFound)
					return
				}

				results[keyClean(key)] = parseDBRows(rows)
				fmt.Printf("DEBUG: results actualizados: %v\n", results[keyClean(key)])
			}

			// --- REST ---
			if restArgs, ok := fn["rest"]; ok {
				args, ok := restArgs.([]interface{})
				if !ok || len(args) != 2 {
					jsonError(w, fmt.Sprintf("ejecutar '%s': argumentos inválidos", key), http.StatusBadRequest)
					return
				}

				url, ok := args[0].(string)
				if !ok {
					jsonError(w, "la URL de rest debe ser string", http.StatusBadRequest)
					return
				}

				config := args[1]
				result, restErr := rest.ExecuteRESTRequest(url, config, values)
				fmt.Printf("DEBUG: resultado REST: %v, err: %v\n", result, restErr)
				if restErr != nil {
					jsonError(w, restErr.Error(), http.StatusInternalServerError)
					return
				}

				results[keyClean(key)] = result
				fmt.Printf("DEBUG: results actualizados: %v\n", results[keyClean(key)])
			}
		}

		fmt.Printf("DEBUG: results finales: %v\n", results)
		writeDynamicResponse(w, cfg, values, results)
	}
}

func keyClean(key string) string {
	return strings.TrimLeft(key, "@$")
}

func parseDBRows(rows []map[string]interface{}) interface{} {
	if len(rows) == 1 {
		return parseDBRow(rows[0])
	}
	out := make([]map[string]interface{}, len(rows))
	for i, row := range rows {
		out[i] = parseDBRow(row)
	}
	return out
}

func parseDBRow(row map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{})
	for k, v := range row {
		if strVal, ok := v.(string); ok {
			var parsed interface{}
			if err := json.Unmarshal([]byte(strVal), &parsed); err == nil {
				out[k] = parsed
			} else {
				out[k] = v
			}
		} else {
			out[k] = v
		}
	}
	return out
}

func writeDynamicResponse(w http.ResponseWriter, cfg model.EndpointConfig, values map[string]string, results map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	var respBody []byte
	var err error

	if len(cfg.Response.Body) == 0 {
		respBody, err = json.Marshal(results)
		if err != nil {
			jsonError(w, fmt.Sprintf("error serializando respuesta: %v", err), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(cfg.Response.Status)
		w.Write(respBody)
		fmt.Println("DEBUG: respuesta enviada (results JSON)")
		return
	}

	resp := make(map[string]interface{})
	for k, tmpl := range cfg.Response.Body {
		if val, ok := results[keyClean(k)]; ok {
			resp[k] = val
		} else {
			resp[k] = interpolateValue(tmpl, values, results)
		}
	}

	respBody, err = json.Marshal(resp)
	if err != nil {
		jsonError(w, fmt.Sprintf("error serializando respuesta: %v", err), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(cfg.Response.Status)
	w.Write(respBody)
	fmt.Println("DEBUG: respuesta enviada (interpolada JSON)")
}

func interpolateValue(tmpl string, values map[string]string, results map[string]interface{}) interface{} {
	re := regexp.MustCompile(`\{\{\s*([@a-zA-Z0-9_\.]+)\s*\}\}`)
	matches := re.FindAllStringSubmatch(tmpl, -1)
	if len(matches) == 0 {
		return tmpl
	}

	res := tmpl
	for _, m := range matches {
		path := m[1]
		var replacement interface{}
		if val, ok := values[path]; ok {
			replacement = val
		} else if strings.HasPrefix(path, "@") {
			replacement = resolveResultPath(strings.TrimPrefix(path, "@"), results)
		} else {
			replacement = m[0]
		}

		switch v := replacement.(type) {
		case map[string]interface{}, []interface{}:
			b, err := json.Marshal(v)
			if err == nil {
				res = strings.ReplaceAll(res, m[0], string(b))
			} else {
				res = strings.ReplaceAll(res, m[0], fmt.Sprint(v))
			}
		default:
			res = strings.ReplaceAll(res, m[0], fmt.Sprint(v))
		}
	}

	// Intentar parsear como JSON final
	var out interface{}
	if err := json.Unmarshal([]byte(res), &out); err == nil {
		return out
	}
	return res
}

func resolveResultPath(path string, results map[string]interface{}) interface{} {
	segments := strings.Split(path, ".")
	var cur interface{} = results[segments[0]]
	for _, seg := range segments[1:] {
		if cur == nil {
			return nil
		}
		switch c := cur.(type) {
		case map[string]interface{}:
			cur = c[seg]
		case []interface{}:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(c) {
				return nil
			}
			cur = c[idx]
		default:
			return nil
		}
	}
	return cur
}

func validateRequest(r *http.Request, ep compiledEndpoint) (map[string]string, error) {
	values := make(map[string]string)

	for k, rx := range ep.paramRegex {
		val := r.URL.Query().Get(k)
		if val == "" || !rx.MatchString(val) {
			return nil, fmt.Errorf("parámetro inválido: %s", k)
		}
		values[k] = val
	}

	for k, rx := range ep.headerRegex {
		val := r.Header.Get(k)
		if k == "Content-Type" {
			val = strings.ToLower(strings.TrimSpace(strings.Split(val, ";")[0]))
		}
		if val == "" || !rx.MatchString(val) {
			return nil, fmt.Errorf("header inválido: %s", k)
		}
		values[k] = val
	}

	if r.Body != nil && len(ep.bodyRegex) > 0 {
		defer r.Body.Close()
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, fmt.Errorf("error leyendo body")
		}

		var bodyMap map[string]interface{}
		if err := json.Unmarshal(bodyBytes, &bodyMap); err != nil {
			return nil, fmt.Errorf("body inválido (JSON)")
		}
		for k, rx := range ep.bodyRegex {
			val, ok := bodyMap[k]
			strVal := fmt.Sprint(val)
			if !ok || !rx.MatchString(strVal) {
				return nil, fmt.Errorf("campo body inválido: %s", k)
			}
			values[k] = strVal
		}
	}
	return values, nil
}

func executeDBQuery(dbname, query string, values map[string]string) ([]map[string]interface{}, error) {
	conn, err := db.ConnectToHost(db.LoadHostConfig())
	if err != nil {
		return nil, fmt.Errorf("error de conexión a base de datos")
	}
	defer conn.Close()

	var args []interface{}
	re := regexp.MustCompile(`\{\{([a-zA-Z0-9_]+)\}\}`)
	placeholderQuery := re.ReplaceAllStringFunc(query, func(m string) string {
		key := strings.Trim(m, "{}")
		if v, ok := values[key]; ok {
			args = append(args, v)
			return "?"
		}
		return "?"
	})
	rows, err := db.ExecQuery(conn, dbname, placeholderQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("error ejecutando query")
	}
	return rows, nil
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		http.Error(w, "Error encoding response", http.StatusInternalServerError)
	}
}

func jsonError(w http.ResponseWriter, msg string, status int) {
	writeJSON(w, status, map[string]string{"error": msg})
}

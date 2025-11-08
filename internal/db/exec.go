package db

import (
	"database/sql"
	"fmt"
	"log"
)

func ExecQuery(conn *sql.DB, dbname string, query string, args ...interface{}) ([]map[string]interface{}, error) {
	log.Printf("DEBUG: seleccionando base de datos %s", dbname)
	if _, err := conn.Exec("USE " + dbname); err != nil {
		return nil, fmt.Errorf("error seleccionando base de datos: %v", err)
	}

	log.Printf("DEBUG: ejecutando query: %s con args: %v", query, args)
	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("error ejecutando consulta: %v", err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("error obteniendo columnas: %v", err)
	}
	log.Printf("DEBUG: columnas obtenidas: %v", columns)

	results := []map[string]interface{}{}
	values := make([]interface{}, len(columns))
	valuePtrs := make([]interface{}, len(columns))

	rowIndex := 0
	for rows.Next() {
		for i := range columns {
			valuePtrs[i] = &values[i]
		}
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("error escaneando fila: %v", err)
		}

		rowMap := make(map[string]interface{})
		for i, col := range columns {
			val := values[i]
			if b, ok := val.([]byte); ok {
				rowMap[col] = string(b)
			} else {
				rowMap[col] = val
			}
		}

		log.Printf("DEBUG: fila %d: %v", rowIndex, rowMap)
		results = append(results, rowMap)
		rowIndex++
	}

	log.Printf("DEBUG: total filas retornadas: %d", len(results))
	return results, nil
}

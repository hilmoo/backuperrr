// Package enumx converts between generated proto enums (DB_SCHEMA_RUN_STATUS_OK) and the
// lowercase strings stored in SQLite text enum columns ("ok").
package enumx

import "strings"

// ToDB returns the database value of a proto enum name, given the enum's prefix
// (e.g. "DB_SCHEMA_RUN_STATUS_").
func ToDB(protoName, prefix string) string {
	return strings.ToLower(strings.TrimPrefix(protoName, prefix))
}

// FromDB returns the proto enum value of a database value, or false when values has no such
// name. values is the generated <Enum>_value map.
func FromDB[E ~int32](dbValue, prefix string, values map[string]int32) (E, bool) {
	v, ok := values[prefix+strings.ToUpper(dbValue)]
	return E(v), ok
}

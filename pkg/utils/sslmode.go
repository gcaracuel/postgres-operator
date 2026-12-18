package utils

import "strings"

// DefaultSSLMode is the sslmode forced on connection strings that are exposed
// through a secondary (client-facing) endpoint such as a PgBouncer pooler.
const DefaultSSLMode = "require"

// EnsureSSLMode returns a space separated connection-argument string, in the
// format expected by libpq DSNs ("sslmode=disable TimeZone=Etc/UTC"), where the
// sslmode parameter is set to mode. Any pre-existing sslmode is replaced, the
// rest of the arguments are kept in their original order.
//
// This is used to make TLS mandatory for the pooler connection strings without
// having to duplicate every argument list in the chart values.
func EnsureSSLMode(args, mode string) string {
	if mode == "" {
		mode = DefaultSSLMode
	}

	fields := strings.Fields(args)
	out := make([]string, 0, len(fields)+1)
	for _, field := range fields {
		if strings.HasPrefix(field, "sslmode=") {
			continue
		}
		out = append(out, field)
	}
	out = append(out, "sslmode="+mode)

	return strings.Join(out, " ")
}

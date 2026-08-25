package log

import "strconv"

// strconvUnquote keeps the round-trip test honest about which package does
// the decoding.
func strconvUnquote(s string) (string, error) { return strconv.Unquote(s) }

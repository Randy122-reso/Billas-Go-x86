// helper kecil lintas file domain.
package domain

import "encoding/json"

func jsonDecode(b []byte, v any) error { return json.Unmarshal(b, v) }

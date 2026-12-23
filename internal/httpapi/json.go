// helper JSON untuk middleware/handlers.
package httpapi

import "encoding/json"

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

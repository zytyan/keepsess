// Export the complete accepted argument surface for the Python SDK generator.
// Discovery hides ignored options, but SDK compatibility must retain them.
package main

import (
	"encoding/json"
	"os"

	"github.com/zytyan/keepsess/internal/mcp"
)

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(mcp.SDKTools()); err != nil {
		panic(err)
	}
}

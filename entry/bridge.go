//go:build vercelbridge

package entry

// Pin the runtime imported by the generated Vercel bootstrap in go.mod.
import _ "github.com/vercel/go-bridge/go/bridge"

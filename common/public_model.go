package common

import (
	"bytes"

	"github.com/MoeForge/moego/ojson"
	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
)

// PublicModelPayload applies the requested alias at the client boundary only.
// Tool arguments and generated content are opaque.
func PublicModelPayload(c *gin.Context, data []byte) []byte {
	if c == nil || !bytes.Contains(data, []byte(`"model"`)) {
		return data
	}
	requested := GetContextKeyString(c, constant.ContextKeyOriginalModel)
	if requested == "" || !ojson.ValidBytes(data) {
		return data
	}
	for _, path := range []string{"model", "response.model", "message.model"} {
		value := ojson.GetBytesNoCopy(data, path)
		if value.Type == ojson.String && value.String() != requested {
			if updated, err := ojson.SetBytes(data, path, requested); err == nil {
				data = updated
			}
		}
	}
	return data
}

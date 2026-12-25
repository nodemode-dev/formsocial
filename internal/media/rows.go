package media

import (
	"path/filepath"

	"github.com/nodemode-dev/formsocial/internal/contract"
)

const assetColumns = `id, kind, name, mime, bytes, sha256, width, height, aspect, duration_ms, fps, vcodec, acodec, has_audio, source, created_at`

func scanAsset(row interface{ Scan(...any) error }) (contract.Asset, error) {
	var a contract.Asset
	var audio int
	err := row.Scan(&a.ID, &a.Kind, &a.Name, &a.Mime, &a.Bytes, &a.SHA256, &a.Width, &a.Height, &a.Aspect, &a.DurationMS, &a.FPS, &a.VCodec, &a.ACodec, &audio, &a.Source, &a.CreatedAt)
	a.HasAudio = audio != 0
	a.Mime = mimeFor(filepath.Ext(a.Name), a.Kind)
	return a, err
}

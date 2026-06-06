package business

import (
	"compress/gzip"
	"context"
	"os"
	"path/filepath"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"

	"github.com/floc/floc-dataset/internal/canon"
)

// BuildReport : résultat du build + tailles des dumps écrits (pour le rapport CLI).
type BuildReport struct {
	Result       *canon.Result
	ManifestSize int64
	WinesSize    int64
	VintageSize  int64
	ApogeeSize   int64
}

// Build récupère les sources EN DIRECT (cachées), produit le dump canonique
// (manifest/wines/vintages, length-delimited gzippé) dans OutDir.
func (b *business) Build(_ context.Context) (*BuildReport, error) {
	res, err := canon.Build(canon.Config{LWINxlsx: b.LWINxlsx, ApogeeCSV: b.ApogeeCSV, VintagesCSV: b.VintagesCSV, Garde: b.Garde, Client: b.Client})
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(b.OutDir, 0o755); err != nil {
		return nil, err
	}

	manSize, err := writeDelimited(filepath.Join(b.OutDir, "manifest.pb.gz"), []proto.Message{res.Manifest})
	if err != nil {
		return nil, err
	}
	wineSize, err := writeDelimited(filepath.Join(b.OutDir, "wines.pb.gz"), msgs(res.Wines))
	if err != nil {
		return nil, err
	}
	vinSize, err := writeDelimited(filepath.Join(b.OutDir, "vintages.pb.gz"), msgs(res.Vintages))
	if err != nil {
		return nil, err
	}

	var apogeeSize int64
	if res.Apogee != nil {
		apogeeSize, err = writeDelimited(filepath.Join(b.OutDir, "apogee.pb.gz"), []proto.Message{res.Apogee})
		if err != nil {
			return nil, err
		}
	}

	return &BuildReport{Result: res, ManifestSize: manSize, WinesSize: wineSize, VintageSize: vinSize, ApogeeSize: apogeeSize}, nil
}

func msgs[T proto.Message](in []T) []proto.Message {
	out := make([]proto.Message, len(in))
	for i, m := range in {
		out[i] = m
	}
	return out
}

func writeDelimited(path string, messages []proto.Message) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close() //nolint:errcheck
	gz := gzip.NewWriter(f)
	for _, m := range messages {
		if _, err := protodelim.MarshalTo(gz, m); err != nil {
			return 0, err
		}
	}
	if err := gz.Close(); err != nil {
		return 0, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

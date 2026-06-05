// Package seed lit le dump canonique (manifest/wines length-delimited gzippé,
// produit par dataset/cmd/build) et l'injecte dans SQLite. Jamais bloquant pour
// les lectures : appelé au démarrage si la base est vide, ou via SyncService.SyncNow.
package seed

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"google.golang.org/protobuf/encoding/protodelim"
	"google.golang.org/protobuf/proto"

	datasetv1 "github.com/floc/floc/gen/floc/dataset/v1"
	"github.com/floc/floc/internal/store"
)

// FromDump lit le dump de dir et (re)seede le catalogue. Renvoie le nb de vins.
func FromDump(ctx context.Context, s *store.Store, dir string) (int, error) {
	var manifest datasetv1.DatasetManifest
	if err := readOne(filepath.Join(dir, "manifest.pb.gz"), &manifest); err != nil {
		return 0, err
	}

	var wines []*datasetv1.Wine
	err := readAll(filepath.Join(dir, "wines.pb.gz"),
		func() proto.Message { return &datasetv1.Wine{} },
		func(m proto.Message) { wines = append(wines, m.(*datasetv1.Wine)) })
	if err != nil {
		return 0, err
	}

	if err := s.SeedWines(ctx, wines); err != nil {
		return 0, err
	}
	_ = s.SetMeta(ctx, "installed_version", manifest.DatasetVersion)
	_ = s.SetMeta(ctx, "schema_version", manifest.SchemaVersion)
	_ = s.SetMeta(ctx, "wine_count", strconv.Itoa(len(wines)))
	return len(wines), nil
}

// DumpExists : true si dir contient au moins le manifeste et les vins.
func DumpExists(dir string) bool {
	for _, f := range []string{"manifest.pb.gz", "wines.pb.gz"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

func readOne(path string, msg proto.Message) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close() //nolint:errcheck
	return protodelim.UnmarshalFrom(bufio.NewReader(gz), msg)
}

func readAll(path string, mk func() proto.Message, emit func(proto.Message)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close() //nolint:errcheck
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close() //nolint:errcheck
	r := bufio.NewReader(gz)
	for {
		m := mk()
		if err := protodelim.UnmarshalFrom(r, m); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		emit(m)
	}
}

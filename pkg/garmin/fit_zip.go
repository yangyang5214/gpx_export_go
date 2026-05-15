package garmin

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
)

// ExtractFITFromActivityZIP returns FIT file bytes from Garmin activity export ZIP data
// (the entry ending with "_ACTIVITY.fit"). Same layout as the official download endpoint.
func ExtractFITFromActivityZIP(zipData []byte) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, err
	}
	for _, f := range r.File {
		if !strings.HasSuffix(f.Name, "_ACTIVITY.fit") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		fit, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		return fit, nil
	}
	return nil, fmt.Errorf("garmin: no _ACTIVITY.fit entry in zip")
}

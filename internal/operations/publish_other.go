//go:build !darwin

package operations

import (
	"errors"
	"os"

	"github.com/petergi/ebook-mechanic-lib/pkg/ebmlib"
)

func (*RepairOperation) publish(string, string, string, checkedWriter) (*ebmlib.RepairResult, error) {
	return nil, errors.New("in-place repair disabled on this platform until verified replacement is available")
}

func planSource(string) (os.FileInfo, error) {
	return nil, errors.New("repair unavailable on this platform")
}

func identity(os.FileInfo) [2]uint64 { return [2]uint64{} }

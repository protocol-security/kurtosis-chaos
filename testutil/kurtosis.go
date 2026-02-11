package testutil

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// GetTestPackageID returns the absolute path to testutil/testing-package
func GetTestPackageID() string {
	_, filename, _, _ := runtime.Caller(0)
	// This file is at: kurtosis-chaos/testutil/kurtosis.go
	testutilDir := filepath.Dir(filename)
	packagePath := filepath.Join(testutilDir, "testing-package")

	// Verify it exists
	if _, err := os.Stat(packagePath); os.IsNotExist(err) {
		panic(fmt.Sprintf("testing-package not found at %s", packagePath))
	}

	path, err := filepath.Abs(packagePath)
	if err != nil {
		panic(fmt.Sprintf("failed to get absolute path of testing-package: %v", err))
	}

	return path
}
